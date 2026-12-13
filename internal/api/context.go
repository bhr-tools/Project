package api

import (
	"net/http"
	"time"

	"github.com/bhr-tools/project/internal/db"
)

// GET /api/context: everything /project needs to propose a plan, in one
// read. Ids are given so that operations can name what they touch; the
// user never sees them.

type ctxStep struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Milestone string    `json:"milestone,omitempty"`
	Note      string    `json:"note,omitempty"`
	WaitsFor  []ctxLink `json:"waits_for,omitempty"`
	NeededBy  []ctxLink `json:"needed_by,omitempty"`
	Worked    float64   `json:"worked_hours,omitempty"` // real hours worked on this step
}

type ctxLink struct {
	Step    int64  `json:"step"`
	Title   string `json:"title"`
	Project string `json:"project"`
	Done    bool   `json:"done,omitempty"`
}

type ctxProject struct {
	ID            int64        `json:"id"`
	Name          string       `json:"name"`
	Color         string       `json:"color,omitempty"` // the project's colour in the app (kit palette), for the sessions app
	Date          string       `json:"date,omitempty"`
	Target        string       `json:"target,omitempty"`        // what its demand aims for: target_days before the date
	TargetPassed  bool         `json:"target_passed,omitempty"` // then it aims for the date itself
	Weekly        float64      `json:"weekly,omitempty"`
	Note          string       `json:"note,omitempty"`
	Left          float64      `json:"left"`
	Unsplit       float64      `json:"unsplit"`
	HoursPerStep  float64      `json:"hours_per_step"`
	Demand        float64      `json:"demand"`
	FirstEstimate *float64     `json:"first_estimate,omitempty"`
	Created       string       `json:"created"`
	Closing       string       `json:"closing,omitempty"`
	Single        bool         `json:"single,omitempty"` // a single task: never split
	Steps         []ctxStep    `json:"steps"`
	DoneCount     int          `json:"done_count"`
	DoneSteps     []ctxDone    `json:"done_steps,omitempty"`    // checked in the app since measure_since: to cross-check, never removed
	Removed       []db.Removed `json:"removed_steps,omitempty"` // deleted in the app since the last /project of it

	Measures     []db.Measure `json:"measures,omitempty"`
	MeasureSince string       `json:"measure_since"`    // the next measure starts here
	StepsSince   int          `json:"steps_done_since"` // steps done since then

	// The real hours, from the sessions app (work sessions sent with this project's id).
	Worked      float64            `json:"worked_hours"`          // all of it
	WorkedSince float64            `json:"worked_since"`          // since the last measure, to the second: about what the next one freezes
	WorkedDays  map[string]float64 `json:"worked_days,omitempty"` // per day since measure_since
}

// A step checked in the app.
type ctxDone struct {
	ID     int64   `json:"id"`
	Title  string  `json:"title"`
	Done   string  `json:"done"`
	Worked float64 `json:"worked_hours,omitempty"` // real hours worked on this step
}

type ctxRecurrence struct {
	Title   string `json:"title"`
	PerWeek int    `json:"per_week"`
	Days    []int  `json:"days,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

type contextOut struct {
	Today       string          `json:"today"`
	TargetDays  int             `json:"target_days"`
	Pace        float64         `json:"pace_h_per_day"`
	Projects    []ctxProject    `json:"projects"`
	Closing     []ctxProject    `json:"closing"`
	Recurrences []ctxRecurrence `json:"recurrences"`
	Notebook    string          `json:"notebook"` // Claude's notebook (for Claude only)
	Proposals   []string        `json:"open_proposals"`
	Ops         []string        `json:"operations"`
}

func (a *API) context(w http.ResponseWriter, r *http.Request) {
	now := a.store.Now()
	v, err := a.view(now)
	if err != nil {
		fail(w, r, err)
		return
	}
	plan, err := a.store.Plan(now.AddDate(0, 0, -7).Format(time.DateOnly))
	if err != nil {
		fail(w, r, err)
		return
	}
	steps := map[int64]db.Step{}
	names := map[int64]string{}
	for _, p := range plan.Projects {
		names[p.ID] = p.Name
		for _, s := range p.Steps {
			steps[s.ID] = s
		}
	}
	link := func(id int64) ctxLink {
		s := steps[id]
		return ctxLink{Step: id, Title: s.Title, Project: names[s.ProjectID], Done: s.Done != ""}
	}
	demand := map[int64]float64{}
	aims := map[int64]viewProject{}
	for _, p := range v.Projects {
		if p.Result != nil {
			demand[p.ID] = p.Demand
		}
		aims[p.ID] = p
	}
	measures := map[int64][]db.Measure{}
	for _, m := range plan.Measures {
		measures[m.ProjectID] = append(measures[m.ProjectID], m)
	}
	neededBy := map[int64][]int64{}
	for _, s := range steps {
		if s.Done == "" {
			for _, w := range s.WaitsFor {
				neededBy[w] = append(neededBy[w], s.ID)
			}
		}
	}

	out := contextOut{Today: v.Today, TargetDays: v.TargetDays, Pace: v.Total, Projects: []ctxProject{}, Closing: []ctxProject{}, Recurrences: []ctxRecurrence{},
		Notebook: plan.Calibration, Proposals: []string{}, Ops: db.OpKinds}
	for _, p := range plan.Projects {
		cp := ctxProject{ID: p.ID, Name: p.Name, Color: p.Color, Date: p.Date, Weekly: p.Weekly, Note: p.Note, Unsplit: p.Unsplit,
			HoursPerStep: p.StepHours, Demand: demand[p.ID], FirstEstimate: p.FirstEstimate, Created: p.Created, Closing: p.Closing, Single: p.Single,
			Steps: []ctxStep{}, Measures: measures[p.ID], Target: aims[p.ID].Target, TargetPassed: aims[p.ID].Over}
		cp.MeasureSince = p.Created[:min(10, len(p.Created))]
		if ms := measures[p.ID]; len(ms) > 0 {
			cp.MeasureSince = ms[len(ms)-1].At[:10]
		}
		worked := db.WorkedOn(plan.Work, p.ID, measureStart(p.Created, measures[p.ID]), now.Location())
		cp.Worked, cp.WorkedSince, cp.WorkedDays = round(worked.Total), round(worked.Since), roundDays(worked.Days)
		open := 0
		for _, s := range p.Steps {
			if s.Done != "" {
				cp.DoneCount++
				if s.Done >= cp.MeasureSince {
					cp.StepsSince++
				}
				if s.Done >= cp.MeasureSince {
					cp.DoneSteps = append(cp.DoneSteps, ctxDone{ID: s.ID, Title: s.Title, Done: s.Done, Worked: round(worked.Steps[s.ID])})
				}
				continue
			}
			open++
			cs := ctxStep{ID: s.ID, Title: s.Title, Milestone: s.Milestone, Note: s.Note, Worked: round(worked.Steps[s.ID])}
			for _, w := range s.WaitsFor {
				cs.WaitsFor = append(cs.WaitsFor, link(w))
			}
			for _, n := range neededBy[s.ID] {
				cs.NeededBy = append(cs.NeededBy, link(n))
			}
			cp.Steps = append(cp.Steps, cs)
		}
		cp.Left = round(float64(open)*p.StepHours + p.Unsplit)
		for _, r := range plan.Removed {
			if r.ProjectID == p.ID {
				cp.Removed = append(cp.Removed, r)
			}
		}
		if p.Closing != "" {
			out.Closing = append(out.Closing, cp)
		} else {
			out.Projects = append(out.Projects, cp)
		}
	}
	for _, r := range plan.Recurrences {
		out.Recurrences = append(out.Recurrences, ctxRecurrence{Title: r.Title, PerWeek: r.PerWeek, Days: r.Days, Minutes: r.Minutes})
	}
	for _, p := range v.Proposals {
		out.Proposals = append(out.Proposals, p.Title)
	}
	writeJSON(w, http.StatusOK, out)
}

// roundDays rounds each day's hours like the other figures.
func roundDays(days map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(days))
	for d, h := range days {
		out[d] = round(h)
	}
	return out
}

// measureStart is the instant the next measure of a project begins: the last
// measure, or the creation of the project when it has none. Zero (count
// everything) when the date cannot be read.
func measureStart(created string, measures []db.Measure) time.Time {
	at := created
	if len(measures) > 0 {
		at = measures[len(measures)-1].At
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}
	}
	return t
}
