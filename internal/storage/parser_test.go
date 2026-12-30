package storage

import (
	"strings"
	"testing"
)

func TestSetTaskStatus(t *testing.T) {
	const doc = "## 2025-06-12\n\n- [ ] A #x\n  > old\n- [ ] dup\n  - [~] nested\n- [ ] dup\n"
	tests := []struct {
		name, raw, status, note string
		line                    int
		want                    string // "" = ошибка
	}{
		{"done with note", "- [ ] A #x", "done", "commit\nabc", 3, strings.Replace(doc, "- [ ] A #x\n  > old\n", "- [x] A #x\n  > old\n  > commit abc\n", 1)},
		{"stale line", "- [ ] A #x", "paused", "", 99, strings.Replace(doc, "- [ ] A", "- [~] A", 1)},
		{"nested keeps indent", "- [~] nested", "open", "n", 6, strings.Replace(doc, "  - [~] nested\n", "  - [ ] nested\n    > n\n", 1)},
		{"duplicate by line", "- [ ] dup", "done", "", 7, "## 2025-06-12\n\n- [ ] A #x\n  > old\n- [ ] dup\n  - [~] nested\n- [x] dup\n"},
		{"ambiguous", "- [ ] dup", "done", "", 1, ""},
		{"missing", "- [ ] nope", "done", "", 3, ""},
		{"not a task", "## 2025-06-12", "done", "", 1, ""},
		{"bad status", "- [ ] A #x", "closed", "", 3, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetTaskStatus(doc, tt.line, tt.raw, tt.status, tt.note)
			if (err != nil) != (tt.want == "") || got != tt.want {
				t.Errorf("got %q, err %v\nwant %q", got, err, tt.want)
			}
		})
	}
}

func TestAppendEntry(t *testing.T) {
	doc := "# P\n\n## 2025-06-12\n\n- [ ] A\n  > note\n\n## 2025-06-13\n\n- [ ] B\n"
	got := AppendEntry(doc, "2025-06-12", "C\n  > why")
	want := "# P\n\n## 2025-06-12\n\n- [ ] A\n  > note\n- [ ] C\n  > why\n\n## 2025-06-13\n\n- [ ] B\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	entries, _ := ParseLog(got)
	if len(entries) != 3 || entries[1].Note != "why" {
		t.Errorf("entries = %+v", entries)
	}
}
