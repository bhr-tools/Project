package api

// Today's tasks for a widget on the tailnet: GET /api/today and
// POST /api/today/done. These two routes alone take no password and no token,
// so they give titles only and may check nothing but what is listed today.

import (
	"mime"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/bhr-tools/kit/httpx"
	"github.com/bhr-tools/project/internal/db"
	"github.com/bhr-tools/project/internal/engine"
)

const maxToday = 30

type todayTask struct {
	ID      string  `json:"id"` // r<habit> or s<step>
	Title   string  `json:"title"`
	Done    bool    `json:"done"`
	Time    *string `json:"time"`    // Project has no time of day: always null
	Project *string `json:"project"` // null for a habit or a single task
	URL     *string `json:"url"`     // always null

	ref int64 // the habit or the step
}

// today is the page's "Today": the habits of the day, the milestones of the
// day, and the single tasks whose date (or target) is today. A project's own
// date is left out: there is nothing to check on it.
func (a *API) today(now time.Time) ([]todayTask, error) {
	v, err := a.view(now) // first: it purges the single tasks of past days
	if err != nil {
		return nil, err
	}
	plan, err := a.store.Plan(engine.DayOf(now).WeekStart().String())
	if err != nil {
		return nil, err
	}

	out := []todayTask{}
	for _, it := range v.TodayItems {
		if it.Kind == "recurrence" {
			out = append(out, todayTask{ID: "r" + strconv.FormatInt(it.ID, 10), Title: it.Title, Done: it.Done, ref: it.ID})
		}
	}
	day := engine.DayOf(now)
	for _, p := range plan.Projects {
		if p.Closing != "" {
			continue
		}
		// A single task: due today, or the day that aims to have it done.
		due := false
		if d := optDay(p.Date); p.Single && d != nil {
			due = *d == day || *d-engine.Day(v.TargetDays) == day
		}
		for _, s := range p.Steps {
			if s.Done != "" && s.Done != v.Today {
				continue
			}
			if !due && (p.Single || s.Milestone != v.Today) {
				continue
			}
			t := todayTask{ID: "s" + strconv.FormatInt(s.ID, 10), Title: s.Title, Done: s.Done != "", ref: s.ID}
			if !p.Single {
				name := p.Name
				t.Project = &name
			}
			out = append(out, t)
		}
	}
	// What is left to do first, so that the limit never hides it.
	slices.SortStableFunc(out, func(x, y todayTask) int {
		switch {
		case x.Done == y.Done:
			return 0
		case y.Done:
			return -1
		}
		return 1
	})
	return out[:min(len(out), maxToday)], nil
}

func (a *API) getToday(w http.ResponseWriter, r *http.Request) {
	now := a.store.Now()
	tasks, err := a.today(now)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": engine.DayOf(now).String(), "canCheck": true, "tasks": tasks})
}

func (a *API) postTodayDone(w http.ResponseWriter, r *http.Request) {
	// Only application/json: a page of another origin cannot send it without a
	// CORS preflight, and no CORS header is ever answered.
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	now := a.store.Now()
	tasks, err := a.today(now)
	if err != nil {
		fail(w, r, err)
		return
	}
	i := slices.IndexFunc(tasks, func(t todayTask) bool { return t.ID == in.ID })
	if i < 0 {
		httpx.WriteError(w, http.StatusNotFound, "Not found")
		return
	}
	if t := tasks[i]; !t.Done {
		if t.ID[0] == 'r' {
			err = a.store.MarkRecurrence(t.ref, engine.DayOf(now).String(), true)
		} else {
			done := true
			err = a.store.UpdateStep(t.ref, db.StepInput{Done: &done})
		}
		if err != nil {
			fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
