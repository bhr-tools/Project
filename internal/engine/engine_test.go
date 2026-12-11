package engine

import (
	"fmt"
	"math"
	"testing"
)

func day(n int) *Day { d := Day(n); return &d }

func steps(prefix string, n int, first int64) []Step {
	var s []Step
	for i := 0; i < n; i++ {
		s = append(s, Step{ID: first + int64(i), Title: fmt.Sprintf("%s%d", prefix, i+1)})
	}
	return s
}

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.01 {
		t.Errorf("%s = %.3f, want %.3f", what, got, want)
	}
}

func TestDatedDemand(t *testing.T) {
	out := Compute(Input{Today: 100, Projects: []Project{
		{ID: 1, Name: "IDM", Date: day(128), StepHours: 2, Unsplit: 22, Steps: steps("s", 9, 1)},
	}})
	r := out.Projects[1]
	near(t, "left", r.Left, 40)
	near(t, "demand", r.Demand, 40.0/28)
	near(t, "total", out.Total, 40.0/28)
}

// The example given to Ben: IDM is due in 28 days with 40 h left, 20 h of
// it from A on; A waits for B, the 4th step of RO (8 h up to it). IDM asks
// 48/28 h a day; A and the rest take 20 h at that pace, so B is due on day
// 28 − 11.67 = 16.33, and RO asks 8/16.33 h a day.
func TestLinkPullsUpstream(t *testing.T) {
	idm := steps("x", 20, 1)
	idm[10].WaitsFor = []int64{104}
	ro := steps("r", 6, 101)
	out := Compute(Input{Today: 0, Projects: []Project{
		{ID: 1, Name: "IDM", Date: day(28), StepHours: 2, Steps: idm},
		{ID: 2, Name: "RO", Date: day(60), StepHours: 2, Steps: ro},
	}})
	near(t, "IDM", out.Projects[1].Demand, 48.0/28)
	near(t, "RO", out.Projects[2].Demand, 8/(28-20/(48.0/28)))
	if out.Projects[2].PulledBy != 11 {
		t.Errorf("RO pulled by %d, want 11", out.Projects[2].PulledBy)
	}
	if out.Ranked[0] != 1 || out.Ranked[1] != 2 {
		t.Errorf("ranked %v", out.Ranked)
	}
}

// A cascade: C waits for B (project 2), whose step before waits for A
// (project 3): project 3 is pulled up through project 2.
func TestCascade(t *testing.T) {
	p1 := steps("a", 3, 1)
	p1[2].WaitsFor = []int64{12}
	p2 := steps("b", 3, 10)
	p2[1].WaitsFor = []int64{21}
	p3 := steps("c", 3, 20)
	out := Compute(Input{Today: 0, Projects: []Project{
		{ID: 1, Name: "one", Date: day(10), StepHours: 1, Steps: p1},
		{ID: 2, Name: "two", StepHours: 1, Steps: p2},
		{ID: 3, Name: "three", StepHours: 1, Steps: p3},
	}})
	if out.Projects[2].Demand <= 0 || out.Projects[3].Demand <= 0 {
		t.Fatalf("not pulled: two %.3f three %.3f", out.Projects[2].Demand, out.Projects[3].Demand)
	}
	if out.Projects[3].PulledBy == 0 {
		t.Errorf("three has no cause")
	}
}

func TestWeeklySlice(t *testing.T) {
	// Day 0 is a Thursday: 4 days to Sunday included.
	done := Day(0)
	s := steps("w", 5, 1)
	s[0].Done = &done
	out := Compute(Input{Today: 0, Projects: []Project{
		{ID: 1, Name: "Wip", Weekly: 3, StepHours: 1, Steps: s},
	}})
	r := out.Projects[1]
	near(t, "week done", r.WeekDone, 1)
	near(t, "demand", r.Demand, 2.0/4)
	near(t, "weekly total", out.Weekly, 0.5)
}

func TestMilestone(t *testing.T) {
	s := steps("s", 4, 1)
	s[1].Milestone = day(2)
	out := Compute(Input{Today: 0, Projects: []Project{
		{ID: 1, Name: "p", Date: day(40), StepHours: 1, Steps: s},
	}})
	near(t, "demand", out.Projects[1].Demand, 1)
}

func TestTotalCountsOnce(t *testing.T) {
	a := steps("a", 2, 1)
	a[1].WaitsFor = []int64{11}
	b := steps("b", 2, 10)
	out := Compute(Input{Today: 0, Projects: []Project{
		{ID: 1, Name: "a", Date: day(10), StepHours: 1, Steps: a},
		{ID: 2, Name: "b", Date: day(20), StepHours: 1, Steps: b},
	}})
	// By day 10: a's 2 h and b's first 2 h; by day 20: 4 h.
	near(t, "dated", out.Dated, 0.4)
}

// A project past its target ranks before one that asks more but is not.
func TestOverRanksFirst(t *testing.T) {
	today := Day(20000)
	near, far := today+3, today+10
	in := Input{Today: today, Projects: []Project{
		{ID: 1, Name: "A", Date: &far, StepHours: 1, Unsplit: 1, Over: true},
		{ID: 2, Name: "B", Date: &near, StepHours: 1, Unsplit: 9},
	}}
	out := Compute(in)
	if out.Ranked[0] != 1 || out.Projects[1].Demand >= out.Projects[2].Demand {
		t.Fatalf("ranked %v, demands %v %v: want the project past its target first though it asks less", out.Ranked, out.Projects[1].Demand, out.Projects[2].Demand)
	}
}

// Ben's example: 60 h over 60 days and 3 h over 3 days both ask 1 h a day,
// but a skipped day costs the second far more, so it comes first.
func TestSkipCost(t *testing.T) {
	out := Compute(Input{Today: 100, Projects: []Project{
		{ID: 1, Name: "Long", Date: day(160), StepHours: 6, Steps: steps("l", 10, 1)},
		{ID: 2, Name: "Short", Date: day(103), StepHours: 1, Steps: steps("s", 3, 20)},
	}})
	near(t, "long demand", out.Projects[1].Demand, 1)
	near(t, "short demand", out.Projects[2].Demand, 1)
	near(t, "long skip", out.Projects[1].Skip, 60.0/59)
	near(t, "short skip", out.Projects[2].Skip, 1.5)
	if out.Ranked[0] != 2 {
		t.Errorf("ranked %v, want Short first", out.Ranked)
	}
	near(t, "skip total", out.SkipTotal, 1.5) // tomorrow the steepest: 3 h over 2 days
}

// A weekly project on Sunday: tomorrow a new week starts, a skipped day
// costs nothing more.
func TestSkipWeeklySunday(t *testing.T) {
	sunday := Day(3) // 1970-01-04
	out := Compute(Input{Today: sunday, Projects: []Project{{ID: 1, Name: "W", Weekly: 3, StepHours: 1, Steps: steps("w", 9, 1)}}})
	near(t, "demand", out.Projects[1].Demand, 3)
	near(t, "skip", out.Projects[1].Skip, 3)
}

// The staircase: the work by the day it is due, each piece once; a step
// another dated step waits for is due with it.
func TestDue(t *testing.T) {
	a := steps("a", 2, 1)
	a[1].Milestone = day(105)
	b := steps("b", 2, 10)
	b[0].WaitsFor = []int64{1} // B's first step waits for A1: A1 is due on day 103
	out := Compute(Input{Today: 100, Projects: []Project{
		{ID: 1, Name: "A", Date: day(120), StepHours: 1, Unsplit: 3, Steps: a},
		{ID: 2, Name: "B", Date: day(103), StepHours: 2, Steps: b},
	}})
	want := []Due{
		{Day: Day(103).String(), Hours: 5, Projects: map[int64]float64{1: 1, 2: 4}, Marks: []Mark{{2, "date"}}},
		{Day: Day(105).String(), Hours: 1, Projects: map[int64]float64{1: 1}, Marks: []Mark{{1, "milestone"}}},
		{Day: Day(120).String(), Hours: 3, Projects: map[int64]float64{1: 3}, Marks: []Mark{{1, "date"}}},
	}
	if fmt.Sprint(out.Due) != fmt.Sprint(want) {
		t.Errorf("due %v, want %v", out.Due, want)
	}
}
