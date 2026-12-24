// Package api is the JSON API of the page and of /project (Claude Code),
// authenticated by the kit: the master password for the page, an app token
// for /project (read the context, send a proposal).
package api

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/bhr-tools/kit/auth"
	"github.com/bhr-tools/kit/httpx"
	"github.com/bhr-tools/project/internal/db"
)

const sessionCookie = "project_session"

// ScopeProject is the scope of the tokens /project uses.
const ScopeProject = "project"

// API holds the handlers.
type API struct {
	store *db.Store
	auth  *auth.Auth
}

var (
	writeJSON = httpx.WriteJSON
	fail      = httpx.Fail
	decode    = httpx.Decode
)

// New returns the API. With noAuth every request is accepted.
func New(store *db.Store, noAuth bool) (*API, error) {
	a := &API{store: store}
	var err error
	if a.auth, err = auth.New(store.DB(), sessionCookie, noAuth); err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	return a, nil
}

// Auth is the kit's, for the tests.
func (a *API) Auth() *auth.Auth { return a.auth }

// Handler routes the API.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	page := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, a.auth.Require(h)) }
	// The page, or /project with its token.
	either := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if a.auth.Authenticated(r) {
				h(w, r)
				return
			}
			if t := a.auth.RequestAppToken(r); t != nil && t.Scope == ScopeProject {
				h(w, r)
				return
			}
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		})
	}

	a.auth.Routes(mux)
	// The widget, on the tailnet: these two alone take no password or token.
	mux.HandleFunc("GET /api/today", a.getToday)
	mux.HandleFunc("POST /api/today/done", a.postTodayDone)
	page("GET /api/state", a.state)
	either("GET /api/context", a.context)
	either("POST /api/proposals", a.addProposal)
	// The sessions app sends the real hours here: it may record time, not change the plan.
	either("PUT /api/work-sessions/{uuid}", a.putWorkSession)

	page("POST /api/projects", a.addProject)
	page("PATCH /api/projects/{id}", a.updateProject)
	page("DELETE /api/projects/{id}", a.deleteProject)
	page("POST /api/projects/{id}/reopen", a.reopenProject)
	page("POST /api/projects/{id}/forget", a.forgetProject)
	page("POST /api/projects/{id}/reset", a.resetProject)
	page("POST /api/projects/{id}/steps", a.addStep)
	page("PATCH /api/steps/{id}", a.updateStep)
	page("POST /api/steps/{id}/move", a.moveStep)
	page("DELETE /api/steps/{id}", a.deleteStep)
	page("POST /api/links", a.link)
	page("DELETE /api/links", a.unlink)
	page("POST /api/restore", a.restore)

	page("POST /api/recurrences", a.saveRecurrence)
	page("PATCH /api/recurrences/{id}", a.saveRecurrence)
	page("DELETE /api/recurrences/{id}", a.deleteRecurrence)
	page("POST /api/recurrences/{id}/move", a.moveRecurrence)
	page("POST /api/recurrences/{id}/done", a.markRecurrence)

	page("GET /api/proposals", a.listProposals)
	page("POST /api/proposals/{id}/apply", a.applyProposal)
	page("POST /api/proposals/{id}/dismiss", a.dismissProposal)
	page("POST /api/proposals/{id}/undo", a.undoProposal)

	page("PATCH /api/settings", a.saveSettings)

	page("GET /api/tokens", a.listTokens)
	page("POST /api/tokens", a.createToken)
	page("DELETE /api/tokens/{id}", a.deleteToken)

	return httpx.RejectCrossSite(mux)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "Invalid id")
		return 0, false
	}
	return id, true
}

func (a *API) state(w http.ResponseWriter, r *http.Request) {
	v, err := a.view(a.store.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// done answers a change with the new state.
func (a *API) done(w http.ResponseWriter, r *http.Request, err error, extra map[string]any) {
	if err != nil {
		fail(w, r, err)
		return
	}
	v, err := a.view(a.store.Now())
	if err != nil {
		fail(w, r, err)
		return
	}
	out := map[string]any{"state": v}
	for k, x := range extra {
		out[k] = x
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) addProject(w http.ResponseWriter, r *http.Request) {
	var in db.ProjectInput
	if !decode(w, r, &in) {
		return
	}
	id, err := a.store.AddProject(in)
	a.done(w, r, err, map[string]any{"id": id})
}

func (a *API) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in db.ProjectInput
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.UpdateProject(id, in), nil)
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	snap, closing, err := a.store.DeleteProject(id)
	a.done(w, r, err, map[string]any{"snapshot": snap, "closing": closing})
}

func (a *API) resetProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	snap, err := a.store.Reset(id)
	a.done(w, r, err, map[string]any{"snapshot": snap})
}

func (a *API) reopenProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a.done(w, r, a.store.Reopen(id), nil)
}

func (a *API) forgetProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	snap, err := a.store.Forget(id)
	a.done(w, r, err, map[string]any{"snapshot": snap})
}

func (a *API) addStep(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		db.StepInput
		After int64 `json:"after"`
	}
	if !ok || !decode(w, r, &in) {
		return
	}
	sid, err := a.store.AddStep(id, in.After, in.StepInput)
	a.done(w, r, err, map[string]any{"id": sid})
}

func (a *API) updateStep(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in db.StepInput
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.UpdateStep(id, in), nil)
}

func (a *API) moveStep(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		ProjectID int64 `json:"project_id"`
		Before    int64 `json:"before"` // 0: at the end
	}
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.MoveStep(id, in.ProjectID, in.Before), nil)
}

func (a *API) deleteStep(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	snap, err := a.store.DeleteStep(id)
	a.done(w, r, err, map[string]any{"snapshot": snap})
}

type linkInput struct {
	Step     int64 `json:"step"`
	WaitsFor int64 `json:"waits_for"`
}

func (a *API) link(w http.ResponseWriter, r *http.Request) {
	var in linkInput
	if !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.Link(in.Step, in.WaitsFor), nil)
}

func (a *API) unlink(w http.ResponseWriter, r *http.Request) {
	var in linkInput
	if !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.Unlink(in.Step, in.WaitsFor), nil)
}

func (a *API) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetDays *int `json:"target_days"`
	}
	if !decode(w, r, &in) {
		return
	}
	var err error
	if in.TargetDays != nil {
		err = a.store.SetTargetDays(*in.TargetDays)
	}
	a.done(w, r, err, nil)
}

func (a *API) restore(w http.ResponseWriter, r *http.Request) {
	var snap db.Snapshot
	if !decode(w, r, &snap) {
		return
	}
	a.done(w, r, a.store.Restore(snap), nil)
}

func (a *API) saveRecurrence(w http.ResponseWriter, r *http.Request) {
	var id int64
	if r.PathValue("id") != "" {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in db.RecurrenceInput
	if !decode(w, r, &in) {
		return
	}
	rid, err := a.store.SaveRecurrence(id, in)
	a.done(w, r, err, map[string]any{"id": rid})
}

func (a *API) deleteRecurrence(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	snap, err := a.store.DeleteRecurrence(id)
	a.done(w, r, err, map[string]any{"snapshot": snap})
}

func (a *API) moveRecurrence(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Index int `json:"index"`
	}
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.MoveRecurrence(id, in.Index), nil)
}

func (a *API) markRecurrence(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Day  string `json:"day"`
		Done bool   `json:"done"`
	}
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.MarkRecurrence(id, in.Day, in.Done), nil)
}

func (a *API) addProposal(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title   string  `json:"title"`
		Summary string  `json:"summary"`
		Ops     []db.Op `json:"ops"`
		// Steps done only: applied at once (the sessions app, when you say "finished").
		AutoApply bool `json:"auto_apply"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.AutoApply {
		id, applied, err := a.store.AddAndApplyDone(in.Title, in.Summary, in.Ops)
		if err != nil {
			fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "applied": applied})
		return
	}
	id, err := a.store.AddProposal(in.Title, in.Summary, in.Ops)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

// PUT /api/work-sessions/{uuid}: records a period of work, or replaces the
// one with the same uuid (a retry never counts twice).
func (a *API) putWorkSession(w http.ResponseWriter, r *http.Request) {
	in := db.WorkSession{UUID: r.PathValue("uuid")}
	var body struct {
		ProjectID int64  `json:"project_id"`
		StepID    int64  `json:"step_id"`
		Start     string `json:"start"`
		End       string `json:"end"`
	}
	if !decode(w, r, &body) {
		return
	}
	in.ProjectID, in.StepID, in.Start, in.End = body.ProjectID, body.StepID, body.Start, body.End
	if err := a.store.PutWorkSession(in); err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) listProposals(w http.ResponseWriter, r *http.Request) {
	list, err := a.store.Proposals(true)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) applyProposal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Chosen []int `json:"chosen"`
	}
	if !ok || !decode(w, r, &in) {
		return
	}
	a.done(w, r, a.store.Apply(id, in.Chosen), nil)
}

func (a *API) dismissProposal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a.done(w, r, a.store.Dismiss(id), nil)
}

func (a *API) undoProposal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a.done(w, r, a.store.UndoApply(id), nil)
}

func (a *API) listTokens(w http.ResponseWriter, r *http.Request) {
	list, err := a.auth.AppTokens()
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) createToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	token, err := a.auth.CreateAppToken(in.Name, ScopeProject)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": token})
}

func (a *API) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := a.auth.DeleteAppToken(id); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
