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
