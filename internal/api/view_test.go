package api

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bhr-tools/project/internal/db"
)

func ptr[T any](v T) *T { return &v }

// A milestone gets the margin of the dates: its steps are asked for some
// days before it, or for the milestone itself once that day is passed.
// A date or an open milestone in the past is listed as late.
func TestMilestoneMarginAndLate(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetTargetDays(3); err != nil {
		t.Fatal(err)
	}
	a := &API{store: store}
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

	// 4 steps of 1 h, a milestone in 10 days on the 2nd: 2 h by day 7.
	far, _ := store.AddProject(db.ProjectInput{Name: ptr("Far"), Date: ptr("2027-03-01"), Left: ptr(4.0)})
	var ids []int64
	for i, m := range []string{"", "2026-12-19", "", ""} {
		in := db.StepInput{Title: ptr(string(rune('A' + i)))}
		if m != "" {
			in.Milestone = ptr(m)
		}
		id, err := store.AddStep(far, 0, in)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	v, err := a.view(now)
	if err != nil {
		t.Fatal(err)
	}
	if got := demand(v, far); got < 2.0/7-0.01 || got > 2.0/7+0.01 {
		t.Fatalf("demand %.3f, want 2 h over 7 days", got)
	}

	// The milestone tomorrow: its margin is passed, it aims for itself.
	if err := store.UpdateStep(ids[1], db.StepInput{Milestone: ptr("2026-12-10")}); err != nil {
		t.Fatal(err)
	}
	v, _ = a.view(now)
	if got := demand(v, far); got < 1.99 || got > 2.01 {
		t.Fatalf("demand %.3f, want 2 h by tomorrow", got)
	}
	if len(v.Late) != 0 {
		t.Fatalf("late %+v, want none", v.Late)
	}

	// Yesterday: late. A project date of two days ago too, listed first.
	if err := store.UpdateStep(ids[1], db.StepInput{Milestone: ptr("2026-12-08")}); err != nil {
		t.Fatal(err)
	}
	old, _ := store.AddProject(db.ProjectInput{Name: ptr("Old"), Date: ptr("2026-12-07"), Left: ptr(1.0)})
	v, _ = a.view(now)
	if len(v.Late) != 2 || v.Late[0].Kind != "date" || v.Late[0].ProjectID != old || v.Late[1].StepID != ids[1] {
		t.Fatalf("late %+v", v.Late)
	}

	// Done, the step is no longer late; the date moved, nor is the project.
	if err := store.UpdateStep(ids[1], db.StepInput{Done: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateProject(old, db.ProjectInput{Date: ptr("2026-12-20")}); err != nil {
		t.Fatal(err)
	}
	v, _ = a.view(now)
	if len(v.Late) != 0 {
		t.Fatalf("late %+v, want none", v.Late)
	}
}

func demand(v *view, id int64) float64 {
	for _, p := range v.Projects {
		if p.ID == id && p.Result != nil {
			return p.Demand
		}
	}
	return -1
}

// /project gets the steps checked since the last measure (to cross-check
// them, never to remove them) and the steps deleted in the app until a
// /project of that project has seen them.
func TestContextDoneAndRemoved(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := &API{store: store}
	store.Now = func() time.Time { return time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC) }
	p, _ := store.AddProject(db.ProjectInput{Name: ptr("P"), Date: ptr("2027-03-01"), Left: ptr(4.0)})
	var ids []int64
	for _, title := range []string{"A", "B", "C"} {
		id, err := store.AddStep(p, 0, db.StepInput{Title: ptr(title), Note: ptr("note " + title)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := store.UpdateStep(ids[0], db.StepInput{Done: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	snap, err := store.DeleteStep(ids[1])
	if err != nil {
		t.Fatal(err)
	}
	read := func() ctxProject {
		rec := httptest.NewRecorder()
		a.context(rec, httptest.NewRequest("GET", "/api/context", nil))
		var out contextOut
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Projects[0]
	}
	cp := read()
	if len(cp.DoneSteps) != 1 || cp.DoneSteps[0].Title != "A" || len(cp.Removed) != 1 || cp.Removed[0].Title != "B" || cp.Removed[0].Note != "note B" {
		t.Fatalf("done %+v removed %+v", cp.DoneSteps, cp.Removed)
	}
	// Undo of the deletion: no longer a deleted step.
	if err := store.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if cp := read(); len(cp.Removed) != 0 {
		t.Fatalf("removed after undo %+v", cp.Removed)
	}
	// Deleted again, then a /project of it (set_left) has seen it.
	if _, err := store.DeleteStep(ids[1]); err != nil {
		t.Fatal(err)
	}
	pid, err := store.AddProposal("t", "", []db.Op{{Op: "set_left", Project: &db.Ref{ID: p}, Left: ptr(3.0)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply(pid, []int{0}); err != nil {
		t.Fatal(err)
	}
	if cp := read(); len(cp.Removed) != 0 || len(cp.DoneSteps) != 1 {
		t.Fatalf("after /project: done %+v removed %+v", cp.DoneSteps, cp.Removed)
	}
}

// A habit's time is spread over the week and added to the total; more than
// an hour is refused.
func TestHabitMinutes(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := &API{store: store}
	if _, err := store.SaveRecurrence(0, db.RecurrenceInput{Title: ptr("Drill"), PerWeek: ptr(7), Minutes: ptr(30)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveRecurrence(0, db.RecurrenceInput{Title: ptr("Run"), PerWeek: ptr(3), Minutes: ptr(60)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveRecurrence(0, db.RecurrenceInput{Title: ptr("Long"), Minutes: ptr(90)}); err == nil {
		t.Fatal("90 min accepted")
	}
	v, err := a.view(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := 0.5 + 3.0/7; v.Habits < want-0.01 || v.Habits > want+0.01 || v.Total < want-0.01 {
		t.Fatalf("habits %.2f total %.2f, want %.2f", v.Habits, v.Total, want)
	}
}
