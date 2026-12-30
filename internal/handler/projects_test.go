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
