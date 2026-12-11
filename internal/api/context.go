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
	Date          string       `json:"date,omitempty"`
	Weekly        float64      `json:"weekly,omitempty"`
	Focus         string       `json:"focus,omitempty"`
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
	RecentDone    []string     `json:"recent_done,omitempty"`
	Measures      []db.Measure `json:"measures,omitempty"`
	MeasureSince  string       `json:"measure_since"`    // the next measure starts here
	StepsSince    int          `json:"steps_done_since"` // steps done since then
}

type ctxRecurrence struct {
	Title   string `json:"title"`
	PerWeek int    `json:"per_week"`
	Days    []int  `json:"days,omitempty"`
}

type contextOut struct {
	Today       string          `json:"today"`
	Pace        float64         `json:"pace_h_per_day"`
	Projects    []ctxProject    `json:"projects"`
	Closing     []ctxProject    `json:"closing"`
	Recurrences []ctxRecurrence `json:"recurrences"`
	Calibration string          `json:"calibration"`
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
	for _, p := range v.Projects {
		if p.Result != nil {
			demand[p.ID] = p.Demand
		}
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

	out := contextOut{Today: v.Today, Pace: v.Total, Projects: []ctxProject{}, Closing: []ctxProject{}, Recurrences: []ctxRecurrence{},
		Calibration: plan.Calibration, Proposals: []string{}, Ops: db.OpKinds}
	for _, p := range plan.Projects {
		cp := ctxProject{ID: p.ID, Name: p.Name, Date: p.Date, Weekly: p.Weekly, Focus: p.Focus, Note: p.Note, Unsplit: p.Unsplit,
			HoursPerStep: p.StepHours, Demand: demand[p.ID], FirstEstimate: p.FirstEstimate, Created: p.Created, Closing: p.Closing, Single: p.Single,
			Steps: []ctxStep{}, Measures: measures[p.ID]}
		cp.MeasureSince = p.Created[:min(10, len(p.Created))]
		if ms := measures[p.ID]; len(ms) > 0 {
			cp.MeasureSince = ms[len(ms)-1].At[:10]
		}
		open := 0
		for _, s := range p.Steps {
			if s.Done != "" {
				cp.DoneCount++
				if s.Done >= cp.MeasureSince {
					cp.StepsSince++
				}
				cp.RecentDone = append(cp.RecentDone, s.Title)
				continue
			}
			open++
			cs := ctxStep{ID: s.ID, Title: s.Title, Milestone: s.Milestone, Note: s.Note}
			for _, w := range s.WaitsFor {
				cs.WaitsFor = append(cs.WaitsFor, link(w))
			}
			for _, n := range neededBy[s.ID] {
				cs.NeededBy = append(cs.NeededBy, link(n))
			}
			cp.Steps = append(cp.Steps, cs)
		}
		if len(cp.RecentDone) > 10 {
			cp.RecentDone = cp.RecentDone[len(cp.RecentDone)-10:]
		}
		cp.Left = round(float64(open)*p.StepHours + p.Unsplit)
		if p.Closing != "" {
			out.Closing = append(out.Closing, cp)
		} else {
			out.Projects = append(out.Projects, cp)
		}
	}
	for _, r := range plan.Recurrences {
		out.Recurrences = append(out.Recurrences, ctxRecurrence{Title: r.Title, PerWeek: r.PerWeek, Days: r.Days})
	}
	for _, p := range v.Proposals {
		out.Proposals = append(out.Proposals, p.Title)
	}
	writeJSON(w, http.StatusOK, out)
}
