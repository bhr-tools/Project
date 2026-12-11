package api

import (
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
	Weekly     float64     `json:"weekly"`
	Focus      string      `json:"focus"`
	Note       string      `json:"note"`
	Closing    string      `json:"closing"`
	Single     bool        `json:"single"`
	Color      string      `json:"color"`
	Unsplit    float64     `json:"unsplit"`
	Steps      []viewStep  `json:"steps"` // open, and done today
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
	Late      bool   `json:"late"`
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
	Dated       float64         `json:"dated"`
	Weekly      float64         `json:"weekly"`
	Total       float64         `json:"total"`
	Through     string          `json:"through"`
	Projects    []viewProject   `json:"projects"` // open ones, most asked first
	Closing     []viewProject   `json:"closing"`
	TodayItems  []todayItem     `json:"today_items"`
	Alerts      []alert         `json:"alerts"`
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

	in := engine.Input{Today: today}
	for _, p := range plan.Projects {
		if p.Closing != "" {
			continue
		}
		ep := engine.Project{ID: p.ID, Name: p.Name, Date: optDay(p.Date), Weekly: p.Weekly, StepHours: p.StepHours, Unsplit: p.Unsplit}
		for _, s := range p.Steps {
			ep.Steps = append(ep.Steps, engine.Step{ID: s.ID, Title: s.Title, Milestone: optDay(s.Milestone), Done: optDay(s.Done), WaitsFor: s.WaitsFor})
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
		Today: today.String(), Weekday: today.Weekday(),
		Dated: round(out.Dated), Weekly: round(out.Weekly), Total: round(out.Total), Through: out.Through,
		Projects: []viewProject{}, Closing: []viewProject{}, TodayItems: []todayItem{}, Alerts: []alert{},
		Recurrences: plan.Recurrences, Proposals: proposals,
	}
	byID := map[int64]viewProject{}
	for _, p := range plan.Projects {
		vp := viewProject{ID: p.ID, Name: p.Name, Date: p.Date, Weekly: p.Weekly, Focus: p.Focus, Note: p.Note, Closing: p.Closing, Single: p.Single, Color: p.Color,
			Unsplit: p.Unsplit, Steps: []viewStep{}, Measure: lastMeasure[p.ID]}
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
			if s.Done == "" || s.Done == v.Today {
				nb := neededBy[s.ID]
				if nb == nil {
					nb = []int64{}
				}
				vp.Steps = append(vp.Steps, viewStep{Step: s, NeededBy: nb})
			}
		}
		if r := out.Projects[p.ID]; r != nil {
			rr := *r
			rr.Left, rr.Demand, rr.Own = round(rr.Left), round(rr.Demand), round(rr.Own)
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
			v.TodayItems = append(v.TodayItems, todayItem{Kind: "recurrence", ID: r.ID, Title: r.Title, Meta: meta, Done: doneToday})
		}
	}
	for _, p := range v.Projects {
		for _, s := range p.Steps {
			if s.Milestone != "" && s.Milestone <= v.Today && (s.Done == "" || s.Done == v.Today) {
				meta := p.Name + " · milestone today"
				if s.Milestone < v.Today {
					meta = p.Name + " · milestone " + s.Milestone
				}
				v.TodayItems = append(v.TodayItems, todayItem{Kind: "milestone", ID: s.ID, ProjectID: p.ID, Title: s.Title, Meta: meta,
					Done: s.Done != "", Late: s.Milestone < v.Today})
			}
		}
		if p.Date != "" && p.Date <= v.Today && p.Left > 0 {
			meta := "due today"
			if p.Date < v.Today {
				meta = "date passed: " + p.Date
			}
			v.TodayItems = append(v.TodayItems, todayItem{Kind: "date", ID: p.ID, ProjectID: p.ID, Title: p.Name, Meta: meta, Late: p.Date < v.Today})
		}
	}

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

func dayNames(days []int) string {
	names := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	var out []string
	for _, d := range days {
		out = append(out, names[d])
	}
	return strings.Join(out, " ")
}
