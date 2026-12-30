package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"easytracker/internal/config"
	"easytracker/internal/storage"
)

func TestUpdateProjectRevision(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), Extensions: []string{".md"}}
	st, err := storage.NewFileStorage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, cfg)
	if err := st.Write("p", "one"); err != nil {
		t.Fatal(err)
	}
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.UpdateProject(w, httptest.NewRequest("PUT", "/api/projects/p", strings.NewReader(body)))
		return w
	}

	w := httptest.NewRecorder()
	h.GetProject(w, httptest.NewRequest("GET", "/api/projects/p", nil))
	rev := w.Header().Get("X-Revision")

	saved := put(`{"content":"two","revision":"` + rev + `"}`)
	if saved.Code != http.StatusNoContent {
		t.Fatalf("fresh revision: %d", saved.Code)
	}
	if w := put(`{"content":"three","revision":"` + rev + `"}`); w.Code != http.StatusConflict {
		t.Fatalf("stale revision: %d", w.Code)
	}
	if got, _ := st.Read("p"); got != "two" {
		t.Fatalf("stale save changed the file: %q", got)
	}
	if w := put(`{"content":"three","revision":"` + saved.Header().Get("X-Revision") + `"}`); w.Code != http.StatusNoContent {
		t.Fatalf("revision from PUT: %d", w.Code)
	}
	if w := put(`{"content":"four"}`); w.Code != http.StatusNoContent {
		t.Fatalf("no revision: %d", w.Code)
	}
}

func TestTicketsAPI(t *testing.T) {
	cfg := &config.Config{DataDir: t.TempDir(), Extensions: []string{".md"}}
	st, err := storage.NewFileStorage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, cfg)
	st.Write("p", "- [ ] a")
	st.Write("other", "<!-- tickets: OTH-3 -->\n")
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.UpdateProject(w, httptest.NewRequest("PUT", "/api/projects/p", strings.NewReader(body)))
		return w
	}
	for _, key := range []string{"oth", "ы", "A"} {
		if w := put(`{"content":"- [ ] a","assign_tickets":true,"ticket_key":"` + key + `"}`); w.Code != http.StatusBadRequest {
			t.Errorf("key %q: %d", key, w.Code)
		}
	}
	w := put(`{"content":"- [ ] a","assign_tickets":true,"ticket_key":"pay"}`)
	got, _ := st.Read("p")
	if w.Code != 200 || got != "<!-- tickets: PAY-1 -->\n- [ ] PAY-1 a" || w.Body.String() != got || w.Header().Get("X-Revision") != revision(got) {
		t.Errorf("%d %q", w.Code, got)
	}

	w = httptest.NewRecorder()
	h.AddProjectEntry(w, httptest.NewRequest("POST", "/api/projects/p/entries", strings.NewReader(`{"text":"b"}`)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"PAY-2"`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
