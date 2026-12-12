package db

import (
	"path/filepath"
	"testing"
	"time"

	kitstore "github.com/bhr-tools/kit/store"
)

const (
	sessionA = "aaaaaaaa-0000-0000-0000-000000000001"
	sessionB = "bbbbbbbb-0000-0000-0000-000000000002"
)

func put(t *testing.T, s *Store, uuid string, project, step int64, start, end string) {
	t.Helper()
	if err := s.PutWorkSession(WorkSession{UUID: uuid, ProjectID: project, StepID: step, Start: start, End: end}); err != nil {
		t.Fatal(err)
	}
}

func TestWorkSessionIsReplacedNotAdded(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	// A running session is sent again and again with a later end.
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T08:10:00Z")
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Work) != 1 {
		t.Fatalf("%d sessions, want 1 (same uuid)", len(plan.Work))
	}
	if h := plan.Work[0].Hours(); h != 1 {
		t.Errorf("hours = %v, want 1", h)
	}
}

func TestWorkSessionRefused(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	ok := WorkSession{UUID: sessionA, ProjectID: id, Start: "2026-11-30T08:00:00Z", End: "2026-11-30T09:00:00Z"}
	cases := map[string]func(w *WorkSession){
		"no uuid":         func(w *WorkSession) { w.UUID = "" },
		"bad start":       func(w *WorkSession) { w.Start = "yesterday" },
		"bad end":         func(w *WorkSession) { w.End = "" },
		"ends before":     func(w *WorkSession) { w.End = "2026-11-30T07:00:00Z" },
		"over 72 hours":   func(w *WorkSession) { w.End = "2026-12-04T08:00:00Z" },
		"negative step":   func(w *WorkSession) { w.StepID = -1 },
		"unknown project": func(w *WorkSession) { w.ProjectID = 999 },
		"no project":      func(w *WorkSession) { w.ProjectID = 0 },
		"odd uuid":        func(w *WorkSession) { w.UUID = "../../etc/passwd" },
	}
	for name, change := range cases {
		w := ok
		change(&w)
		if err := s.PutWorkSession(w); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if plan, _ := s.Plan("2026-11-30"); len(plan.Work) != 0 {
		t.Errorf("a refused session was recorded: %+v", plan.Work)
	}
}

func TestWorkedOnSumsPerProjectDayAndStep(t *testing.T) {
	s := open(t)
	a, _ := s.AddProject(ProjectInput{Name: ptr("A")})
	b, _ := s.AddProject(ProjectInput{Name: ptr("B")})
	step7, _ := s.AddStep(a, 0, StepInput{Title: ptr("Seven")})
	step8, _ := s.AddStep(a, 0, StepInput{Title: ptr("Eight")})
	put(t, s, sessionA, a, step7, "2026-11-20T09:00:00Z", "2026-11-20T10:00:00Z") // before the period
	put(t, s, sessionB, a, step8, "2026-11-30T09:00:00Z", "2026-11-30T10:30:00Z")
	put(t, s, "cccccccc-0000", b, 0, "2026-11-30T09:00:00Z", "2026-11-30T09:30:00Z")
	plan, _ := s.Plan("2026-11-30")
	w := WorkedOn(plan.Work, a, time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC), time.UTC)
	if w.Total != 2.5 || w.Since != 1.5 || w.Days["2026-11-30"] != 1.5 || len(w.Days) != 1 {
		t.Errorf("worked = %+v", w)
	}
	if w.Steps[step7] != 1 || w.Steps[step8] != 1.5 {
		t.Errorf("per step = %+v", w.Steps)
	}
}

func TestWorkedDayFollowsTheTimezone(t *testing.T) {
	// 23:30 UTC is already the next day in Paris.
	w := WorkSession{Start: "2026-11-30T23:30:00Z", End: "2026-12-01T00:00:00Z"}
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("no timezone database")
	}
	if got := w.Day(paris); got != "2026-12-01" {
		t.Errorf("day = %q", got)
	}
}

func TestWorkSurvivesUndo(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
	pid, err := s.AddProposal("rename", "", []Op{{Op: "update_project", Project: &Ref{ID: id}, Name: ptr("N7 bis")}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(pid, []int{0}); err != nil {
		t.Fatal(err)
	}
	if err := s.UndoApply(pid); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Work) != 1 || len(plan.Projects) != 1 || plan.Projects[0].Name != "N7" {
		t.Errorf("after undo: %d sessions, projects %+v", len(plan.Work), plan.Projects)
	}
}

func TestReusedProjectIDStartsWithoutOldHours(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("Old")})
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
	// Deleted for good (the closing was skipped): the id is free again.
	if _, err := s.Forget(id); err != nil {
		t.Fatal(err)
	}
	newID, _ := s.AddProject(ProjectInput{Name: ptr("New")})
	if newID != id {
		t.Skipf("the id was not reused (%d, %d): nothing to check", id, newID)
	}
	if plan, _ := s.Plan("2026-11-30"); WorkedOn(plan.Work, newID, time.Time{}, time.UTC).Total != 0 {
		t.Error("the new project inherited the hours of the deleted one")
	}
}

func TestDeleteWithoutHoursIsImmediate(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("Nothing measured")})
	_, closing, err := s.DeleteProject(id)
	if err != nil || closing {
		t.Fatalf("closing = %v, err = %v", closing, err)
	}
	if plan, _ := s.Plan("2026-11-30"); len(plan.Projects) != 0 {
		t.Errorf("project still there: %+v", plan.Projects)
	}
}

// The server's real database has the old schema (with the Focus column) and
// real projects: opening it must keep them, and drop only the Focus name.
func TestMigrationKeepsTheProjectsOfAnOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project.db")
	old, err := kitstore.Open(path, migrations[:len(migrations)-1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO projects (id, name, created, focus, color) VALUES (7, 'IDM 2', '2026-11-01', 'IDM 2', '#eb6f92')`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO steps (project_id, title, position) VALUES (7, 'Metamodel', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`INSERT INTO measures (project_id, at, since, hours, steps) VALUES (7, '2026-11-20T10:00:00Z', '2026-11-01', 5, 3)`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatalf("the old database does not open: %v", err)
	}
	defer s.Close()
	plan, err := s.Plan("2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Projects) != 1 || plan.Projects[0].Name != "IDM 2" || len(plan.Projects[0].Steps) != 1 || len(plan.Measures) != 1 || plan.Measures[0].Hours != 5 {
		t.Fatalf("after the migration: %+v / %+v", plan.Projects, plan.Measures)
	}
	put(t, s, sessionA, 7, 0, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
}

func TestAWeekendWithoutSleepIsAccepted(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	put(t, s, sessionA, id, 0, "2026-11-27T08:00:00Z", "2026-11-29T20:00:00Z") // 60 h
}

// A step that is not in the project is dropped, the hours stay the project's.
func TestAStepOfAnotherProjectIsDropped(t *testing.T) {
	s := open(t)
	a, _ := s.AddProject(ProjectInput{Name: ptr("A")})
	b, _ := s.AddProject(ProjectInput{Name: ptr("B")})
	mine, _ := s.AddStep(a, 0, StepInput{Title: ptr("Mine")})
	theirs, _ := s.AddStep(b, 0, StepInput{Title: ptr("Theirs")})
	put(t, s, sessionA, a, mine, "2026-11-30T08:00:00Z", "2026-11-30T09:00:00Z")
	put(t, s, sessionB, a, theirs, "2026-11-30T09:00:00Z", "2026-11-30T10:00:00Z")
	put(t, s, "cccccccc-0000", a, 9999, "2026-11-30T10:00:00Z", "2026-11-30T11:00:00Z")
	plan, _ := s.Plan("2026-11-30")
	w := WorkedOn(plan.Work, a, time.Time{}, time.UTC)
	if w.Total != 3 || w.Steps[mine] != 1 || w.Steps[0] != 2 || w.Steps[theirs] != 0 {
		t.Errorf("worked = %+v", w)
	}
}

// A session running at the instant of a measure is cut in two: no hour is counted twice or lost.
func TestASessionCutByTheInstantOfAMeasure(t *testing.T) {
	s := open(t)
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC) } // the project exists before the work
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	// 08:00 to 10:00; the measure is taken at 09:00 (the store clock).
	put(t, s, sessionA, id, 0, "2026-11-30T08:00:00Z", "2026-11-30T10:00:00Z")
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }
	measure(t, s, id)
	// At 11:00 the next measure takes the second hour only.
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 11, 0, 0, 0, time.UTC) }
	measure(t, s, id)
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Measures) != 2 || plan.Measures[0].Hours != 1 || plan.Measures[1].Hours != 1 {
		t.Errorf("measures = %+v, want 1 h then 1 h", plan.Measures)
	}
}

// The hours are counted when the proposal is applied, not when it was written.
func TestMeasureFromWorkCountsAtApplyTime(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }
	pid, err := s.AddProposal("measure", "", []Op{{Op: "measure", Project: &Ref{ID: id}, FromWork: true, StepsDone: 2}})
	if err != nil {
		t.Fatal(err)
	}
	// Worked after the proposal was written, before it is applied.
	put(t, s, sessionA, id, 0, "2026-11-30T09:00:00Z", "2026-11-30T10:30:00Z")
	s.Now = func() time.Time { return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC) }
	if err := s.Apply(pid, []int{0}); err != nil {
		t.Fatal(err)
	}
	plan, _ := s.Plan("2026-11-30")
	if len(plan.Measures) != 1 || plan.Measures[0].Hours != 1.5 || plan.Measures[0].Steps != 2 || plan.Measures[0].Since != "2026-11-30" {
		t.Errorf("measures = %+v", plan.Measures)
	}
}

func measure(t *testing.T, s *Store, id int64) {
	t.Helper()
	pid, err := s.AddProposal("measure", "", []Op{{Op: "measure", Project: &Ref{ID: id}, FromWork: true}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(pid, []int{0}); err != nil {
		t.Fatal(err)
	}
}

// "Finished" in the sessions app checks the step at once, without Review.
func TestStepsDoneAreAppliedAtOnce(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	step, _ := s.AddStep(id, 0, StepInput{Title: ptr("Metamodel")})
	s.AddStep(id, 0, StepInput{Title: ptr("OCL")}) // a second step, which must stay open
	ops := []Op{{Op: "done_step", Step: &Ref{ID: step}, Why: "Finished in the sessions app"}}
	pid, applied, err := s.AddAndApplyDone("N7: step done", "", ops)
	if err != nil || !applied {
		t.Fatalf("applied = %v, err = %v", applied, err)
	}
	p := project(t, s, id)
	for _, st := range p.Steps {
		if (st.ID == step) != (st.Done != "") {
			t.Errorf("step %d done = %q (only step %d should be done)", st.ID, st.Done, step)
		}
	}
	list, _ := s.Proposals(true)
	if len(list) != 1 || list[0].Status != "applied" || list[0].ID != pid {
		t.Errorf("proposals = %+v", list)
	}
	if open, _ := s.Proposals(false); len(open) != 0 {
		t.Errorf("an applied proposal still waits in Review: %+v", open)
	}
	// No full-plan undo: it would erase what changed since.
	if err := s.UndoApply(pid); err == nil {
		t.Error("the plan was restored from an old snapshot")
	}
}

func TestOnlyStepsDoneAreAppliedAtOnce(t *testing.T) {
	s := open(t)
	id, _ := s.AddProject(ProjectInput{Name: ptr("N7")})
	step, _ := s.AddStep(id, 0, StepInput{Title: ptr("Metamodel")})
	bad := [][]Op{
		{{Op: "set_left", Project: &Ref{ID: id}, Left: ptr(1.0)}},
		{{Op: "done_step", Step: &Ref{ID: step}}, {Op: "notebook", Line: "x"}},
		{{Op: "done_step"}}, // no step
		{},
	}
	for i, ops := range bad {
		if _, applied, err := s.AddAndApplyDone("x", "", ops); err == nil || applied {
			t.Errorf("case %d accepted", i)
		}
	}
	if list, _ := s.Proposals(true); len(list) != 0 {
		t.Errorf("a refused proposal was recorded: %+v", list)
	}
	if project(t, s, id).Steps[0].Done != "" {
		t.Error("a step was checked")
	}
}

func TestAStepThatIsGoneIsRefusedNotApplied(t *testing.T) {
	s := open(t)
	if _, applied, err := s.AddAndApplyDone("x", "", []Op{{Op: "done_step", Step: &Ref{ID: 4242}}}); err == nil || applied {
		t.Errorf("applied = %v, err = %v", applied, err)
	}
}
