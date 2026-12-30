package storage

import (
	"strings"
	"testing"

	"easytracker/internal/config"
)

func TestAssignTickets(t *testing.T) {
	in := "# T\n\n- [ ] one\n  - [~] nested\n- [x] done\n- [ ] AB-7 has\n- [ ] UTF-8 fix\r\n```\n- [ ] code\n```\n"
	want := "<!-- tickets: AB-10 -->\n# T\n\n- [ ] AB-8 one\n  - [~] AB-9 nested\n- [x] done\n- [ ] AB-7 has\n- [ ] AB-10 UTF-8 fix\r\n```\n- [ ] code\n```\n"
	got := AssignTickets(in, "AB")
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	if again := AssignTickets(got, "ZZ"); again != got {
		t.Errorf("not idempotent:\n%q", again)
	}
	if AssignTickets(in, "") != in {
		t.Error("changed a project without a key")
	}
	entries, _ := ParseLog(got)
	if entries[0].Ticket != "AB-8" || entries[0].Text != "one" || entries[2].Ticket != "" || entries[4].Text != "UTF-8 fix" {
		t.Errorf("entries = %+v", entries)
	}
}

func TestAddTaskNumbers(t *testing.T) {
	// Номер удалённой задачи (AB-5) повторно не выдаётся.
	got, ticket := AddTask("<!-- tickets: AB-5 -->\n# T\n", "2025-06-12", "x", "ZZ")
	if ticket != "AB-6" || got != "<!-- tickets: AB-6 -->\n# T\n\n## 2025-06-12\n\n- [ ] AB-6 x" {
		t.Errorf("%s %q", ticket, got)
	}
	if got, _ := AddTask("---\na: b\n---\n# T\n", "2025-06-12", "x", "ZZ"); !strings.HasPrefix(got, "---\na: b\n---\n<!-- tickets: ZZ-1 -->\n# T") {
		t.Errorf("front matter is not first: %q", got)
	}
}

func TestSuggestTicketKey(t *testing.T) {
	st, err := NewFileStorage(&config.Config{DataDir: t.TempDir(), Extensions: []string{".md"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ id, want string }{
		{"site", "SITE"}, {"easytracker", "EASY"}, {"my-web-shop", "MWS"}, {"my-wide-screen", "MYW"},
		{"easy", "EAS"}, {"2025", "TASK"}, {"2026", "TASK2"}, {"inbox", "INBOX"}, {"site", "SITE"},
	} {
		key, err := SuggestTicketKey(st, c.id)
		if err != nil || key != c.want {
			t.Errorf("%s: got %s, %v, want %s", c.id, key, err, c.want)
		}
		st.Write(c.id, SetTickets("", key, 0))
	}
}
