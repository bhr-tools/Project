package db

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhr-tools/kit/palette"
	kitstore "github.com/bhr-tools/kit/store"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { s.Close() })
	return s
}

func ptr[T any](v T) *T { return &v }

func project(t *testing.T, s *Store, id int64) Project {
	t.Helper()
	plan, err := s.Plan("2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plan.Projects {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no project %d", id)
	return Project{}
}

func TestLegacyImport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "project.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		if _, err := old.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`)
	for _, tbl := range []string{"projects", "tasks", "recurrences", "completions", "groups", "runs"} {
		exec(`CREATE TABLE "` + tbl + `" (key TEXT PRIMARY KEY, pos INTEGER NOT NULL, data TEXT NOT NULL)`)
	}
	exec(`INSERT INTO meta VALUES ('auth', '{"password_hash":"v2$600000$00$11"}')`)
	exec(`INSERT INTO projects VALUES ('1', 0, '{"id":1,"name":"IDM","group":"Cours","deadline":"2026-12-28","rest":20}')`)
	exec(`INSERT INTO projects VALUES ('2', 1, '{"id":2,"name":"RO","group":"Cours","deadline":"2027-01-15"}')`)
	exec(`INSERT INTO tasks VALUES ('10', 0, '{"id":10,"project_id":1,"title":"Metamodel","weight":2,"order":0}')`)
	exec(`INSERT INTO tasks VALUES ('11', 1, '{"id":11,"project_id":1,"title":"Tina","weight":3,"order":1,"prereqs":[20]}')`)
	exec(`INSERT INTO tasks VALUES ('12', 2, '{"id":12,"project_id":1,"title":"Old","weight":1,"order":2,"done":"2026-10-01"}')`)
	exec(`INSERT INTO tasks VALUES ('20', 3, '{"id":20,"project_id":2,"title":"TP4","weight":1,"order":0,"deadline":"2026-12-14"}')`)
	exec(`INSERT INTO tasks VALUES ('30', 4, '{"id":30,"project_id":0,"title":"Passport","weight":0.5,"order":0}')`)
	exec(`INSERT INTO recurrences VALUES ('5', 0, '{"id":5,"title":"Drill","per_week":7,"weight":0.5}')`)
	// A completion of this week: the import keeps only those.
	monday := time.Now().AddDate(0, 0, -((int(time.Now().Weekday()) + 6) % 7)).Format(time.DateOnly)
	exec(`INSERT INTO completions VALUES ('0', 0, '{"recurrence_id":5,"day":"` + monday + `","weight":0.5}')`)
	old.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := os.Stat(path + ".v1-backup"); err != nil {
		t.Errorf("no backup: %v", err)
	}
	plan, err := s.Plan("2026-11-01")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]Project{}
	for _, p := range plan.Projects {
		names[p.Name] = p
	}
	idm := names["IDM"]
	if idm.Date != "2026-12-28" || idm.Unsplit != 20 || idm.StepHours != 2.5 || len(idm.Steps) != 2 {
		t.Errorf("IDM = %+v", idm)
	}
	if len(idm.Steps[1].WaitsFor) != 1 || idm.Steps[1].WaitsFor[0] != names["RO"].Steps[0].ID {
		t.Errorf("link lost: %+v", idm.Steps[1])
	}
	if names["RO"].Steps[0].Milestone != "2026-12-14" {
		t.Errorf("milestone lost")
	}
	if _, ok := names["Tasks"]; !ok {
		t.Errorf("no Tasks project")
	}
	if len(plan.Recurrences) != 1 || len(plan.Recurrences[0].Done) != 1 {
		t.Errorf("recurrences = %+v", plan.Recurrences)
	}
	var hash string
	if err := s.db.QueryRow(`SELECT value FROM auth_settings WHERE key = 'password_hash'`).Scan(&hash); err != nil || hash != "v2$600000$00$11" {
		t.Errorf("password: %q %v", hash, err)
	}
	if ok, _ := exists(s.db, `SELECT 1 FROM sqlite_master WHERE name LIKE 'legacy_%'`); ok {
		t.Errorf("legacy tables left")
	}
	// A second start changes nothing.
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := s2.Plan("2026-11-01")
	if len(p2.Projects) != len(plan.Projects) {
		t.Errorf("projects %d then %d", len(plan.Projects), len(p2.Projects))
	}
	s2.Close()
}

func TestLeftAndSteps(t *testing.T) {
	s := open(t)
	id, err := s.AddProject(ProjectInput{Name: ptr("IDM"), Date: ptr("2026-12-28")})
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"a", "b", "c", "d"} {
		if _, err := s.AddStep(id, 0, StepInput{Title: ptr(title)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.UpdateProject(id, ProjectInput{Left: ptr(40.0), Unsplit: ptr(20.0)}); err != nil {
		t.Fatal(err)
	}
	p := project(t, s, id)
	if p.StepHours != 5 || p.Unsplit != 20 || p.FirstEstimate == nil || *p.FirstEstimate != 40 {
		t.Errorf("project = %+v", p)
	}
	// Left alone, the work not split yet keeps its share.
	if err := s.UpdateProject(id, ProjectInput{Left: ptr(28.0)}); err != nil {
		t.Fatal(err)
	}
	if p = project(t, s, id); p.StepHours != 2 || p.Unsplit != 20 {
		t.Errorf("after left 28: %+v", p)
	}
	// Move d first.
	d := p.Steps[3].ID
	if err := s.MoveStep(d, 0, p.Steps[0].ID); err != nil {
		t.Fatal(err)
	}
	if p = project(t, s, id); p.Steps[0].Title != "d" || p.Steps[3].Title != "c" {
		t.Errorf("order: %v", titles(p))
	}
	// Delete and put back.
	snap, err := s.DeleteStep(p.Steps[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(snap)
	var back Snapshot
	_ = json.Unmarshal(raw, &back)
	if err := s.Restore(back); err != nil {
		t.Fatal(err)
	}
	if p = project(t, s, id); strings.Join(titles(p), "") != "dabc" {
		t.Errorf("restored order: %v", titles(p))
	}
}

func titles(p Project) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Title)
	}
	return out
}

func TestLinksRefuseCycles(t *testing.T) {
	s := open(t)
	a, _ := s.AddProject(ProjectInput{Name: ptr("A")})
	b, _ := s.AddProject(ProjectInput{Name: ptr("B")})
	a1, _ := s.AddStep(a, 0, StepInput{Title: ptr("a1")})
	a2, _ := s.AddStep(a, 0, StepInput{Title: ptr("a2")})
	b1, _ := s.AddStep(b, 0, StepInput{Title: ptr("b1")})
	b2, _ := s.AddStep(b, 0, StepInput{Title: ptr("b2")})
	if err := s.Link(a2, b1); err != nil {
		t.Fatal(err)
	}
	if err := s.Link(b2, a1); err != nil {
		t.Fatal(err) // no cycle: a1 → a2 ← b1 → b2 ← a1
	}
	if err := s.Link(b1, a2); err == nil {
		t.Error("cycle accepted")
	}
	if err := s.Link(a2, a1); err == nil {
		t.Error("link inside a project accepted")
	}
}

func TestProposal(t *testing.T) {
	s := open(t)
	ro, _ := s.AddProject(ProjectInput{Name: ptr("RO"), Date: ptr("2027-01-15")})
	tp4, _ := s.AddStep(ro, 0, StepInput{Title: ptr("TP4")})
	ops := []Op{
		{Op: "add_project", Ref: "idm", Name: ptr("IDM 2"), Date: ptr("2026-12-28"), Focus: ptr("IDM 2")},
		{Op: "add_steps", Project: &Ref{Ref: "idm"}, Steps: []NewStep{
			{Ref: "s1", Title: "Metamodel"},
			{Ref: "s2", Title: "Check the nets", WaitsFor: []Ref{{ID: tp4}}},
		}},
		{Op: "set_left", Project: &Ref{Ref: "idm"}, Left: ptr(30.0), Unsplit: ptr(10.0)},
		{Op: "calibration", Line: "Report writing: ×0.3"},
	}
	// Refused at once when it does not apply.
	if _, err := s.AddProposal("bad", "", []Op{{Op: "link", Step: &Ref{ID: 999}, WaitsFor: &Ref{ID: tp4}}}); err == nil {
		t.Error("bad proposal accepted")
	}
	if err := s.CheckProposal("IDM 2", ops); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Proposals(true); len(list) != 0 {
		t.Fatal("a check kept the proposal")
	}
	id, err := s.AddProposal("IDM 2", "first split", ops)
	if err != nil {
		t.Fatal(err)
	}
	if plan, _ := s.Plan("2026-11-30"); len(plan.Projects) != 1 {
		t.Fatal("the dry run left changes")
	}
	list, err := s.Proposals(false)
	if err != nil || len(list) != 1 || !strings.Contains(list[0].Lines[2].Text, "waits for RO · “TP4”") || len(list[0].Lines) != 5 {
		t.Fatalf("proposals = %+v %v", list, err)
	}
	// Steps without their project: refused.
	if err := s.Apply(id, []int{1}); err == nil || !strings.Contains(err.Error(), "needs operation 1") {
		t.Errorf("apply without the project: %v", err)
	}
	if err := s.Apply(id, []int{0, 1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Projects) != 2 || len(plan.Projects[1].Steps) != 2 || plan.Projects[1].StepHours != 10 {
		t.Fatalf("applied: %+v", plan.Projects)
	}
	if !strings.Contains(plan.Calibration, "×0.3") {
		t.Errorf("calibration = %q", plan.Calibration)
	}
	if err := s.UndoApply(id); err != nil {
		t.Fatal(err)
	}
	plan, _ = s.Plan("2026-11-30")
	if len(plan.Projects) != 1 || plan.Calibration != "" {
		t.Errorf("after undo: %+v %q", plan.Projects, plan.Calibration)
	}
	// Dismissed, then Undo: open again, nothing applied.
	if err := s.Dismiss(id); err != nil {
		t.Fatal(err)
	}
	if err := s.UndoApply(id); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.Proposals(false); len(list) != 1 || list[0].Status != "open" {
		t.Errorf("after undoing the dismissal: %+v", list)
	}
	if plan, _ := s.Plan("2026-11-30"); len(plan.Projects) != 1 {
		t.Errorf("undoing a dismissal changed the plan: %+v", plan.Projects)
	}
}

func TestClosing(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("IDM 1"), Focus: ptr("IDM")})
	_, closing, err := s.DeleteProject(id)
	if err != nil || !closing {
		t.Fatalf("closing %v %v", closing, err)
	}
	pid, err := s.AddProposal("close", "", []Op{
		{Op: "measure", Project: &Ref{ID: id}, Since: "2026-11-01", Hours: 5, StepsDone: 4},
		{Op: "close", Project: &Ref{ID: id}, Line: "IDM 1: estimated 18 h, real 5 h"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(pid, []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Projects) != 0 || !strings.Contains(plan.Calibration, "real 5 h") {
		t.Errorf("after close: %+v %q", plan.Projects, plan.Calibration)
	}
}

func TestSingleTask(t *testing.T) {
	s := open(t)
	id, err := s.AddProject(ProjectInput{Name: ptr("Contrôle d'analyse"), Date: ptr("2026-12-04"), Left: ptr(2.0), Single: true})
	if err != nil {
		t.Fatal(err)
	}
	p := project(t, s, id)
	if !p.Single || len(p.Steps) != 1 || p.Steps[0].Title != "Contrôle d'analyse" || p.StepHours != 2 || p.Unsplit != 0 {
		t.Fatalf("single = %+v", p)
	}
	if err := s.UpdateProject(id, ProjectInput{Name: ptr("Contrôle")}); err != nil {
		t.Fatal(err)
	}
	if p = project(t, s, id); p.Steps[0].Title != "Contrôle" {
		t.Errorf("step not renamed: %q", p.Steps[0].Title)
	}
	if err := s.UpdateStep(p.Steps[0].ID, StepInput{Done: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeSingles("2026-11-30"); err != nil {
		t.Fatal(err)
	}
	project(t, s, id) // kept the day it is done (undo)
	if err := s.PurgeSingles("2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if plan, _ := s.Plan("2026-11-30"); len(plan.Projects) != 0 {
		t.Errorf("not purged: %+v", plan.Projects)
	}
	// A second step makes it a project.
	id2, _ := s.AddProject(ProjectInput{Name: ptr("Lettre"), Single: true})
	if _, err := s.AddStep(id2, 0, StepInput{Title: ptr("Relire")}); err != nil {
		t.Fatal(err)
	}
	if project(t, s, id2).Single {
		t.Error("still single with two steps")
	}
}

func TestReset(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("IDM"), Date: ptr("2026-12-28")})
	other, _ := s.AddProject(ProjectInput{Name: ptr("CV")})
	var steps []int64
	for _, title := range []string{"a", "b", "c"} {
		sid, err := s.AddStep(id, 0, StepInput{Title: ptr(title)})
		if err != nil {
			t.Fatal(err)
		}
		steps = append(steps, sid)
	}
	cv, _ := s.AddStep(other, 0, StepInput{Title: ptr("cv")})
	if err := s.Link(cv, steps[2]); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateProject(id, ProjectInput{Left: ptr(30.0), Unsplit: ptr(6.0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateStep(steps[0], StepInput{Done: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Reset(id)
	if err != nil {
		t.Fatal(err)
	}
	p := project(t, s, id)
	if len(p.Steps) != 1 || p.Steps[0].ID != steps[0] || p.Unsplit != 22 {
		t.Errorf("after reset: unsplit %v, steps %+v", p.Unsplit, p.Steps)
	}
	if c := project(t, s, other); len(c.Steps[0].WaitsFor) != 0 {
		t.Errorf("link kept: %+v", c.Steps[0])
	}
	if err := s.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if p = project(t, s, id); len(p.Steps) != 3 || p.Unsplit != 6 {
		t.Errorf("after undo: unsplit %v, %d steps", p.Unsplit, len(p.Steps))
	}
	if c := project(t, s, other); len(c.Steps[0].WaitsFor) != 1 {
		t.Errorf("link not restored: %+v", c.Steps[0])
	}
}

// Each new step can be chosen alone: one left out, the next takes its place.
func TestProposalStepByStep(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("IDM")})
	a, _ := s.AddStep(id, 0, StepInput{Title: ptr("a")})
	s.AddStep(id, 0, StepInput{Title: ptr("z")})
	pid, err := s.AddProposal("next", "", []Op{{Op: "add_steps", Project: &Ref{ID: id}, After: &Ref{ID: a}, Steps: []NewStep{
		{Title: "b", Note: "done when b"}, {Title: "c"}, {Title: "d"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := s.Proposals(false)
	if len(list[0].Lines) != 3 || list[0].Lines[0].Note != "done when b" || list[0].Lines[0].Project != "IDM" {
		t.Fatalf("lines = %+v", list[0].Lines)
	}
	if err := s.Apply(pid, []int{0, 2}); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, st := range project(t, s, id).Steps {
		titles = append(titles, st.Title)
	}
	if strings.Join(titles, " ") != "a b d z" {
		t.Errorf("steps = %v", titles)
	}
}

func TestColors(t *testing.T) {
	// Existing projects get the palette in creation order (the migration).
	path := filepath.Join(t.TempDir(), "project.db")
	old, err := kitstore.Open(path, migrations[:2])
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"A", "B", "C"} {
		if _, err := old.Exec(`INSERT INTO projects (name, created) VALUES (?, '2026-11-01')`, name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.Exec(`DELETE FROM projects WHERE name = 'B'`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if a, c := project(t, s, 1).Color, project(t, s, 3).Color; a != palette.Nth(0) || c != palette.Nth(1) {
		t.Errorf("migrated colours: %s %s", a, c)
	}
	// A new project takes the colour after the last one created.
	id, err := s.AddProject(ProjectInput{Name: ptr("D")})
	if err != nil {
		t.Fatal(err)
	}
	if got := project(t, s, id).Color; got != palette.Nth(2) {
		t.Errorf("new colour %s, want %s", got, palette.Nth(2))
	}
}

func TestLengthLimits(t *testing.T) {
	s := open(t)
	long := strings.Repeat("é", maxTitle+1)
	if _, err := s.AddProject(ProjectInput{Name: ptr(long)}); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("long name accepted: %v", err)
	}
	id, err := s.AddProject(ProjectInput{Name: ptr(strings.Repeat("é", maxTitle))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStep(id, 0, StepInput{Title: ptr(long)}); err == nil {
		t.Fatal("long step title accepted")
	}
	step, err := s.AddStep(id, 0, StepInput{Title: ptr("a")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateStep(step, StepInput{Note: ptr(strings.Repeat("x", maxNote+1))}); err == nil {
		t.Fatal("long note accepted")
	}
	if err := s.UpdateProject(id, ProjectInput{Note: ptr(strings.Repeat("x", maxNote+1))}); err == nil {
		t.Fatal("long project note accepted")
	}
	if err := s.UpdateStep(step, StepInput{Note: ptr(strings.Repeat("x", maxNote))}); err != nil {
		t.Fatal(err)
	}
}

// done_step marks an open step done (kept, out of the plan); notebook
// replaces Claude's notebook whole, lines kept; Undo puts both back.
func TestDoneStepAndNotebook(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, _ := s.AddProject(ProjectInput{Name: ptr("P"), Date: ptr("2027-03-01"), Left: ptr(4.0)})
	st, _ := s.AddStep(p, 0, StepInput{Title: ptr("A")})
	id, err := s.AddProposal("t", "", []Op{
		{Op: "done_step", Step: &Ref{ID: st}},
		{Op: "notebook", Line: "maths: chapter ≈ 1.5–2 h\nreports: section ≈ 0.5–1 h  "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(id, []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-01-01")
	if plan.Projects[0].Steps[0].Done == "" {
		t.Fatal("step not done")
	}
	if plan.Calibration != "maths: chapter ≈ 1.5–2 h\nreports: section ≈ 0.5–1 h\n" {
		t.Fatalf("notebook %q", plan.Calibration)
	}
	if err := s.UndoApply(id); err != nil {
		t.Fatal(err)
	}
	plan, _ = s.Plan("2026-01-01")
	if plan.Projects[0].Steps[0].Done != "" || plan.Calibration != "" {
		t.Fatalf("after undo: done %q notebook %q", plan.Projects[0].Steps[0].Done, plan.Calibration)
	}
}

// The periods tried on the pace chart are kept on the server (the same on
// every device); those over are left out, bad ones refused.
func TestPacePeriods(t *testing.T) {
	s := open(t)
	if got, err := s.PacePeriods(); err != nil || len(got) != 0 {
		t.Fatalf("empty: %v %v", got, err)
	}
	list := []PacePeriod{
		{Label: " Holidays ", From: "2026-12-20", To: "2026-12-27", Rate: 2, Shown: true},
		{Label: "Old", From: "2026-11-01", To: "2026-11-10", Rate: 1},
	}
	if err := s.SetPacePeriods(list); err != nil {
		t.Fatal(err)
	}
	got, err := s.PacePeriods()
	if err != nil || len(got) != 1 || got[0].Label != "Holidays" || got[0].Rate != 2 || !got[0].Shown {
		t.Fatalf("got %+v %v", got, err)
	}
	for _, bad := range []PacePeriod{
		{From: "2026-12-27", To: "2026-12-20"},
		{From: "2026-12-20", To: "2026-12-27", Rate: 25},
		{From: "soon", To: "2026-12-27"},
	} {
		if err := s.SetPacePeriods([]PacePeriod{bad}); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	if err := s.SetPacePeriods(nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.PacePeriods(); len(got) != 0 {
		t.Fatalf("not cleared: %+v", got)
	}
}

func TestApplyNew(t *testing.T) {
	s := open(t)
	ops := []Op{{Op: "add_project", Ref: "p", Name: ptr("PF"), Date: ptr("2027-01-20"), Focus: ptr("PF")}}
	if _, err := s.ApplyNew("bad", "", []Op{{Op: "done_step", Step: &Ref{ID: 999}}}); err == nil {
		t.Error("bad proposal applied")
	}
	id, err := s.ApplyNew("PF", "new project", ops)
	if err != nil {
		t.Fatal(err)
	}
	if plan, _ := s.Plan("2026-12-15"); len(plan.Projects) != 1 {
		t.Fatalf("not applied: %+v", plan.Projects)
	}
	if open, _ := s.Proposals(false); len(open) != 0 {
		t.Errorf("an applied proposal waits in Review: %+v", open)
	}
	if err := s.UndoApply(id); err != nil {
		t.Fatal(err)
	}
	if plan, _ := s.Plan("2026-12-15"); len(plan.Projects) != 0 {
		t.Errorf("after undo: %+v", plan.Projects)
	}
	// Undo keeps the colours of the projects it puts back.
	if _, err := s.ApplyNew("PF again", "", ops); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-12-15")
	id2, err := s.ApplyNew("second", "", []Op{{Op: "set_left", Project: &Ref{ID: plan.Projects[0].ID}, Left: ptr(5.0), Unsplit: ptr(5.0)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UndoApply(id2); err != nil {
		t.Fatal(err)
	}
	if plan, _ := s.Plan("2026-12-15"); len(plan.Projects) != 1 || plan.Projects[0].Color == "" {
		t.Errorf("after undo: %+v", plan.Projects)
	}
}

// A column added to a table must be added to snapshotColumns too, or Undo
// loses it (the project colours were lost this way).
func TestSnapshotColumns(t *testing.T) {
	s := open(t)
	for table, cols := range snapshotColumns {
		rows, err := s.db.Query(`SELECT name FROM pragma_table_info(?)`, table)
		if err != nil {
			t.Fatal(err)
		}
		var have []string
		for rows.Next() {
			var c string
			rows.Scan(&c)
			have = append(have, c)
		}
		rows.Close()
		for _, c := range have {
			if !slices.Contains(cols, c) {
				t.Errorf("%s.%s is not in snapshotColumns", table, c)
			}
		}
	}
}
