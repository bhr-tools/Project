package api

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/bhr-tools/project/internal/db"
	"github.com/bhr-tools/project/internal/engine"
)

// The state the page shows, worked out on every read: the page draws it and
// sends changes, nothing more.

type viewStep struct {
	db.Step
	NeededBy []int64 `json:"needed_by"` // steps of other projects waiting for this one
}

type viewProject struct {
	ID         int64       `json:"id"`
	Name       string      `json:"name"`
	Date       string      `json:"date"`
	Target     string      `json:"target"` // dated: the day it aims to be done by (its date minus the target days)
	Over       bool        `json:"over"`   // the target is passed: the date itself is aimed for
	Weekly     float64     `json:"weekly"`
	Worked     float64     `json:"worked"`   // the real hours, from the sessions app
	HasWork    bool        `json:"has_work"` // it has work sessions, however short: deleting it waits for its last measure
	Note       string      `json:"note"`
	Closing    string      `json:"closing"`
	Single     bool        `json:"single"`
	Color      string      `json:"color"`
	Unsplit    float64     `json:"unsplit"`
	Steps      []viewStep  `json:"steps"` // open ones: a checked step leaves the views (kept for /project)
	DoneCount  int         `json:"done_count"`
	Measure    *db.Measure `json:"measure"`     // the last one
	SinceSteps int         `json:"since_steps"` // steps done since the last measure (or the start)
	Since      string      `json:"since"`       // the day that period starts
	*engine.Result
}

type todayItem struct {
	Kind      string `json:"kind"` // recurrence, milestone, date
	ID        int64  `json:"id"`   // recurrence, step or project
	ProjectID int64  `json:"project_id,omitempty"`
	Title     string `json:"title"`
	Meta      string `json:"meta"`
	Done      bool   `json:"done"`
}

// A date in the past: the app asks to move it or remove it before anything
// else.
type lateItem struct {
	Kind      string `json:"kind"` // date (a project's) or milestone (a step's)
	ProjectID int64  `json:"project_id"`
	StepID    int64  `json:"step_id,omitempty"`
	Project   string `json:"project"`
	Title     string `json:"title,omitempty"` // the step
	Date      string `json:"date"`
	Single    bool   `json:"single,omitempty"`
}

type alert struct {
	Kind      string `json:"kind"` // close, split, proposal
	ProjectID int64  `json:"project_id,omitempty"`
	Proposal  int64  `json:"proposal,omitempty"`
	Text      string `json:"text"`
	Cmd       string `json:"cmd,omitempty"`
}

type view struct {
	Today       string          `json:"today"`
	Weekday     int             `json:"weekday"`
	TargetDays  int             `json:"target_days"`
	Dated       float64         `json:"dated"`
	Weekly      float64         `json:"weekly"`
	Total       float64         `json:"total"`
	Through     string          `json:"through"`
	SkipTotal   float64         `json:"skip_total"` // the total tomorrow if nothing is done today
	Habits      float64         `json:"habits"`     // h/day the habits take, on average over the week (in the total)
	Due         []engine.Due    `json:"due"`        // the dated work by the day it is due (the staircase)
	Projects    []viewProject   `json:"projects"`   // open ones, most asked first
	Closing     []viewProject   `json:"closing"`
	TodayItems  []todayItem     `json:"today_items"`
	Alerts      []alert         `json:"alerts"`
	Late        []lateItem      `json:"late"` // dates passed, the oldest first
	Recurrences []db.Recurrence `json:"recurrences"`
	Proposals   []db.Proposal   `json:"proposals"`
}

func optDay(s string) *engine.Day {
	if s == "" {
		return nil
	}
	d, err := engine.ParseDay(s)
	if err != nil {
		return nil
	}
	return &d
}

// aimDay is what a date asks for: some days before it, or the date itself
// once that day is passed.
func aimDay(d *engine.Day, today engine.Day, margin int) *engine.Day {
	if d == nil {
		return nil
	}
	t := *d - engine.Day(margin)
	if today > t {
		return d
	}
	return &t
}

func (a *API) view(now time.Time) (*view, error) {
	today := engine.DayOf(now)
	monday := today.WeekStart().String()
	if err := a.store.PurgeSingles(today.String()); err != nil {
		return nil, err
	}
	plan, err := a.store.Plan(monday)
	if err != nil {
		return nil, err
	}
	proposals, err := a.store.Proposals(false)
	if err != nil {
		return nil, err
	}

	targetDays, err := a.store.TargetDays()
	if err != nil {
		return nil, err
	}
	// A dated project aims for its target, some days before its date; once
	// the target is passed, for the date itself. A milestone gets the same
	// margin.
	target := map[int64]engine.Day{}
	over := func(p db.Project) bool { t, ok := target[p.ID]; return ok && today > t }
	aim := func(p db.Project) *engine.Day {
		d := optDay(p.Date)
		if d == nil {
			return nil
		}
		t := *d - engine.Day(targetDays)
		target[p.ID] = t
		if today > t {
			return d
		}
		return &t
	}

	in := engine.Input{Today: today}
	for _, p := range plan.Projects {
		if p.Closing != "" {
			continue
		}
		ep := engine.Project{ID: p.ID, Name: p.Name, Date: aim(p), Weekly: p.Weekly, StepHours: p.StepHours, Unsplit: p.Unsplit}
		ep.Over = over(p) // after aim, which sets the target
		for _, s := range p.Steps {
			ep.Steps = append(ep.Steps, engine.Step{ID: s.ID, Title: s.Title, Milestone: aimDay(optDay(s.Milestone), today, targetDays), Done: optDay(s.Done), WaitsFor: s.WaitsFor})
		}
		in.Projects = append(in.Projects, ep)
	}
	out := engine.Compute(in)

	neededBy := map[int64][]int64{}
	for _, p := range plan.Projects {
		for _, s := range p.Steps {
			if s.Done == "" {
				for _, w := range s.WaitsFor {
					neededBy[w] = append(neededBy[w], s.ID)
				}
			}
		}
	}
	lastMeasure := map[int64]*db.Measure{}
	for i := range plan.Measures {
		m := &plan.Measures[i]
		lastMeasure[m.ProjectID] = m
	}

	v := &view{
		Today: today.String(), Weekday: today.Weekday(), TargetDays: targetDays,
		Dated: round(out.Dated), Weekly: round(out.Weekly), Total: round(out.Total), Through: out.Through, SkipTotal: round(out.SkipTotal), Due: out.Due,
		Projects: []viewProject{}, Closing: []viewProject{}, TodayItems: []todayItem{}, Alerts: []alert{}, Late: []lateItem{},
		Recurrences: plan.Recurrences, Proposals: proposals,
	}
	// Habits with a time: their hours of the week spread over its days,
	// added to the total like the weekly projects.
	for _, r := range plan.Recurrences {
		v.Habits += float64(r.PerWeek*r.Minutes) / 60 / 7
	}
	v.Habits = round(v.Habits)
	v.Total = round(v.Total + v.Habits)
	v.SkipTotal = round(v.SkipTotal + v.Habits)
	if v.Due == nil {
		v.Due = []engine.Due{}
	}
	for i := range v.Due {
		v.Due[i].Hours = round(v.Due[i].Hours)
	}
	hasWork := map[int64]bool{}
	for _, s := range plan.Work {
		hasWork[s.ProjectID] = true
	}
	byID := map[int64]viewProject{}
	for _, p := range plan.Projects {
		vp := viewProject{ID: p.ID, Name: p.Name, Date: p.Date, Weekly: p.Weekly, Worked: round(db.WorkedOn(plan.Work, p.ID, time.Time{}, time.UTC).Total), HasWork: hasWork[p.ID], Note: p.Note, Closing: p.Closing, Single: p.Single, Color: p.Color,
			Unsplit: p.Unsplit, Steps: []viewStep{}, Measure: lastMeasure[p.ID]}
		if t, ok := target[p.ID]; ok {
			vp.Target, vp.Over = t.String(), today > t
		}
		vp.Since = p.Created[:min(10, len(p.Created))]
		if vp.Measure != nil {
			vp.Since = vp.Measure.At[:min(10, len(vp.Measure.At))]
		}
		for _, s := range p.Steps {
			if s.Done != "" {
				vp.DoneCount++
				if s.Done >= vp.Since {
					vp.SinceSteps++
				}
			}
			if s.Done == "" {
				nb := neededBy[s.ID]
				if nb == nil {
					nb = []int64{}
				}
				vp.Steps = append(vp.Steps, viewStep{Step: s, NeededBy: nb})
			}
		}
		if r := out.Projects[p.ID]; r != nil {
			rr := *r
			rr.Left, rr.Demand, rr.Own, rr.Skip = round(rr.Left), round(rr.Demand), round(rr.Own), round(rr.Skip)
			rr.WeekDone, rr.WeekLeft = round(rr.WeekDone), round(rr.WeekLeft)
			vp.Result = &rr
		}
		if p.Closing != "" {
			v.Closing = append(v.Closing, vp)
		} else {
			byID[p.ID] = vp
		}
	}
	for _, id := range out.Ranked {
		v.Projects = append(v.Projects, byID[id])
	}

	// Today: the recurrences of the day, the milestones and dates reached.
	for _, r := range plan.Recurrences {
		doneToday := slices.Contains(r.Done, v.Today)
		count := 0
		for _, d := range r.Done {
			if d >= monday && d <= v.Today {
				count++
			}
		}
		onDay := len(r.Days) == 0 || slices.Contains(r.Days, v.Weekday)
		if doneToday || (onDay && count < r.PerWeek) {
			meta := "every day"
			switch {
			case len(r.Days) > 0:
				meta = dayNames(r.Days)
			case r.PerWeek < 7:
				meta = fmt.Sprintf("%d of %d this week", count, r.PerWeek)
			}
			if r.Minutes > 0 {
				meta += fmt.Sprintf(" · %s", minutesLabel(r.Minutes))
			}
			v.TodayItems = append(v.TodayItems, todayItem{Kind: "recurrence", ID: r.ID, Title: r.Title, Meta: meta, Done: doneToday})
		}
	}
	for _, p := range v.Projects {
		for _, s := range p.Steps {
			if s.Milestone == "" {
				continue
			}
			if s.Milestone < v.Today && s.Done == "" {
				v.Late = append(v.Late, lateItem{Kind: "milestone", ProjectID: p.ID, StepID: s.ID, Project: p.Name, Title: s.Title, Date: s.Milestone})
			}
			if s.Milestone == v.Today && (s.Done == "" || s.Done == v.Today) {
				v.TodayItems = append(v.TodayItems, todayItem{Kind: "milestone", ID: s.ID, ProjectID: p.ID, Title: s.Title, Meta: p.Name + " · milestone today", Done: s.Done != ""})
			}
		}
		if p.Target != "" && p.Target == v.Today && p.Target != p.Date && p.Left > 0 {
			v.TodayItems = append(v.TodayItems, todayItem{Kind: "date", ID: p.ID, ProjectID: p.ID, Title: p.Name, Meta: "target today"})
		}
		if p.Date != "" && p.Date < v.Today {
			v.Late = append(v.Late, lateItem{Kind: "date", ProjectID: p.ID, Project: p.Name, Date: p.Date, Single: p.Single})
		}
		if p.Date == v.Today && p.Left > 0 {
			v.TodayItems = append(v.TodayItems, todayItem{Kind: "date", ID: p.ID, ProjectID: p.ID, Title: p.Name, Meta: "due today"})
		}
	}
	// The oldest first; a project's date before its milestones.
	slices.SortStableFunc(v.Late, func(a, b lateItem) int {
		return cmp.Or(strings.Compare(a.Date, b.Date), strings.Compare(a.Kind, b.Kind))
	})

	// Alerts: what to run in Claude Code, the proposals waiting.
	for _, pr := range proposals {
		v.Alerts = append(v.Alerts, alert{Kind: "proposal", Proposal: pr.ID, Text: "Proposal waiting: " + pr.Title})
	}
	for _, p := range v.Closing {
		v.Alerts = append(v.Alerts, alert{Kind: "close", ProjectID: p.ID, Text: p.Name + " is waiting to be closed", Cmd: "/project"})
	}
	for _, p := range v.Projects {
		if p.Result == nil || p.Open > 0 {
			continue
		}
		// Work not split yet, a weekly rhythm, or a dated project never split:
		// it needs its next steps. One whose steps are all done is finished.
		if p.Unsplit > 0 || p.Weekly > 0 || (p.Date != "" && p.Date > v.Today && p.DoneCount == 0) {
			v.Alerts = append(v.Alerts, alert{Kind: "split", ProjectID: p.ID, Text: p.Name + " has no step left", Cmd: "/project " + p.Name})
		}
	}
	return v, nil
}

func round(x float64) float64 { return math.Round(x*100) / 100 }

func minutesLabel(m int) string {
	if m == 60 {
		return "1 h"
	}
	return fmt.Sprintf("%d min", m)
}

func dayNames(days []int) string {
	names := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	var out []string
	for _, d := range days {
		out = append(out, names[d])
	}
	return strings.Join(out, " ")
}
