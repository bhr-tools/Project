package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bhr-tools/kit/palette"
	"github.com/bhr-tools/project/internal/db"
)

const workUUID = "aaaaaaaa-0000-0000-0000-000000000001"

// The sessions app uses the token of /project: it may record hours, and
// those hours show in /api/context (per project, per step), without a name to match.
func TestWorkSessionsThroughTheTokenReachTheContext(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.Now = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	a, err := New(store, false)
	if err != nil {
		t.Fatal(err)
	}
	// Until a password is set the kit leaves the API open: set one, as the real server has.
	if err := a.Auth().SetPassword("a long enough password for the test"); err != nil {
		t.Fatal(err)
	}
	token, err := a.Auth().CreateAppToken("sessions", ScopeProject)
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.Auth().CreateAppToken("other", "something-else")
	if err != nil {
		t.Fatal(err)
	}
	store.Now = func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) } // the project exists before the work
	project, _ := store.AddProject(db.ProjectInput{Name: ptr("IDM 2"), Date: ptr("2027-01-20"), Left: ptr(10.0)})
	step, _ := store.AddStep(project, 0, db.StepInput{Title: ptr("Metamodel")})
	store.Now = func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	h := a.Handler()

	send := func(token, uuid, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/work-sessions/"+uuid, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	body := func(end string) string {
		b, _ := json.Marshal(map[string]any{"project_id": project, "step_id": step, "start": "2026-12-12T09:00:00Z", "end": end})
		return string(b)
	}

	if rec := send("", workUUID, body("2026-12-12T10:00:00Z")); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a token: %d", rec.Code)
	}
	if rec := send(other, workUUID, body("2026-12-12T10:00:00Z")); rec.Code != http.StatusUnauthorized {
		t.Errorf("a token of another scope: %d", rec.Code)
	}
	// Twice the same session (a retry), then longer: one session of 2 h.
	for _, end := range []string{"2026-12-12T10:00:00Z", "2026-12-12T10:00:00Z", "2026-12-12T11:00:00Z"} {
		if rec := send(token, workUUID, body(end)); rec.Code != http.StatusOK {
			t.Fatalf("send: %d %s", rec.Code, rec.Body)
		}
	}
	if rec := send(token, "bbbbbbbb-0000", `{"project_id":999,"start":"2026-12-12T09:00:00Z","end":"2026-12-12T10:00:00Z"}`); rec.Code != http.StatusNotFound {
		t.Errorf("an unknown project: %d, want 404", rec.Code)
	}
	if rec := send(token, "cccccccc-0000", `{"project_id":1,"start":"nope","end":"2026-12-12T10:00:00Z"}`); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a bad date: %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/context", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var ctx struct {
		Projects []struct {
			Name        string             `json:"name"`
			Color       string             `json:"color"`
			Worked      float64            `json:"worked_hours"`
			WorkedSince float64            `json:"worked_since"`
			WorkedDays  map[string]float64 `json:"worked_days"`
			Steps       []struct {
				Worked float64 `json:"worked_hours"`
			} `json:"steps"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ctx); err != nil || len(ctx.Projects) != 1 {
		t.Fatalf("context: %v %s", err, rec.Body)
	}
	p := ctx.Projects[0]
	if p.Worked != 2 || p.WorkedSince != 2 || p.WorkedDays["2026-12-12"] != 2 || p.Steps[0].Worked != 2 {
		t.Errorf("context hours = %+v", p)
	}
	// The sessions app paints each project in its own colour: the context must carry the one the app shows.
	if !slices.Contains(palette.Colors, p.Color) {
		t.Errorf("context colour = %q, want one of the kit palette", p.Color)
	}
	if rec := send(token, "dddddddd-0000", `{"start":"2026-12-12T09:00:00Z","end":"2026-12-12T10:00:00Z"}`); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("no project: %d, want a 400", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `"focus"`) {
		t.Error("the context still mentions focus")
	}
}

// The sessions app says "finished": the step is checked at once, and only that.
func TestAutoApplyIsLimitedToStepsDone(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a, err := New(store, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Auth().SetPassword("a long enough password for the test"); err != nil {
		t.Fatal(err)
	}
	token, _ := a.Auth().CreateAppToken("sessions", ScopeProject)
	project, _ := store.AddProject(db.ProjectInput{Name: ptr("IDM 2"), Left: ptr(10.0)})
	step, _ := store.AddStep(project, 0, db.StepInput{Title: ptr("Metamodel")})
	h := a.Handler()
	post := func(body map[string]any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/proposals", strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	// Anything else than steps done is refused, and nothing is recorded.
	if rec := post(map[string]any{"title": "x", "auto_apply": true, "ops": []map[string]any{{"op": "set_left", "project": project, "left": 1}}}); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("another operation: %d %s", rec.Code, rec.Body)
	}
	// Without auto_apply the proposal waits, as before.
	if rec := post(map[string]any{"title": "waits", "ops": []map[string]any{{"op": "done_step", "step": step}}}); rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), `"applied"`) {
		t.Errorf("without auto_apply: %d %s", rec.Code, rec.Body)
	}
	if p, _ := store.Plan("2026-12-01"); p.Projects[0].Steps[0].Done != "" {
		t.Fatal("a proposal that was not asked to apply itself was applied")
	}
	// The open one is dismissed so only the new one counts below.
	list, _ := store.Proposals(false)
	if err := store.Dismiss(list[0].ID); err != nil {
		t.Fatal(err)
	}
	rec := post(map[string]any{"title": "now", "auto_apply": true, "ops": []map[string]any{{"op": "done_step", "step": step, "why": "Finished"}}})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"applied":true`) {
		t.Fatalf("auto apply: %d %s", rec.Code, rec.Body)
	}
	if p, _ := store.Plan("2026-12-01"); p.Projects[0].Steps[0].Done == "" {
		t.Error("the step was not checked")
	}
}
