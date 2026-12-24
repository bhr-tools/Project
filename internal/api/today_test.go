package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bhr-tools/project/internal/db"
)

func TestTodayWithoutATokenListsAndChecksOnlyToday(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "project.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	store.Now = func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }
	a, err := New(store, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Auth().SetPassword("a long enough password for the test"); err != nil {
		t.Fatal(err)
	}
	project, _ := store.AddProject(db.ProjectInput{Name: ptr("IDM"), Date: ptr("2027-01-20"), Left: ptr(10.0)})
	store.AddStep(project, 0, db.StepInput{Title: ptr("Metamodel"), Milestone: ptr("2026-12-23")})
	later, _ := store.AddStep(project, 0, db.StepInput{Title: ptr("Later")})
	if _, err := store.AddProject(db.ProjectInput{Name: ptr("Call"), Date: ptr("2026-12-23"), Single: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveRecurrence(0, db.RecurrenceInput{Title: ptr("Read"), PerWeek: ptr(7)}); err != nil {
		t.Fatal(err)
	}
	h := a.Handler()

	call := func(method, path, contentType, body string, header ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	list := func() map[string]map[string]any {
		rec := call("GET", "/api/today", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("today: %d %s", rec.Code, rec.Body)
		}
		var out struct {
			Date     string
			CanCheck bool
			Tasks    []map[string]any
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Date != "2026-12-23" || !out.CanCheck {
			t.Fatalf("head: %s", rec.Body)
		}
		byTitle := map[string]map[string]any{}
		for _, x := range out.Tasks {
			byTitle[x["title"].(string)] = x
		}
		return byTitle
	}

	tasks := list()
	if len(tasks) != 3 || tasks["Metamodel"]["project"] != "IDM" || tasks["Call"]["project"] != nil || tasks["Read"] == nil {
		t.Fatalf("tasks: %v", tasks)
	}

	// The other routes keep their password.
	if rec := call("GET", "/api/state", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("state: %d", rec.Code)
	}
	body := `{"id":"` + tasks["Call"]["id"].(string) + `"}`
	if rec := call("POST", "/api/today/done", "text/plain", body); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", rec.Code)
	}
	if rec := call("POST", "/api/today/done", "application/json", body, "Sec-Fetch-Site", "cross-site"); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site: %d", rec.Code)
	}
	rec := call("OPTIONS", "/api/today/done", "", "", "Origin", "https://example.com", "Access-Control-Request-Method", "POST")
	if rec.Code < 400 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("preflight: %d %v", rec.Code, rec.Header())
	}
	notToday := `{"id":"s` + strconv.FormatInt(later, 10) + `"}`
	if rec := call("POST", "/api/today/done", "application/json", notToday); rec.Code != http.StatusNotFound {
		t.Errorf("a step of another day: %d", rec.Code)
	}
	// Each one checked, twice (a retry), stays listed as done.
	for _, x := range tasks {
		for range 2 {
			if rec := call("POST", "/api/today/done", "application/json; charset=utf-8", `{"id":"`+x["id"].(string)+`"}`); rec.Code != http.StatusOK {
				t.Fatalf("done %v: %d %s", x["title"], rec.Code, rec.Body)
			}
		}
	}
	after := list()
	for _, name := range []string{"Metamodel", "Call", "Read"} {
		if after[name]["done"] != true {
			t.Errorf("%s not done: %v", name, after[name])
		}
	}
}
