package agent

import (
	"fmt"
	"sort"
	"strings"

	"easytracker/internal/storage"
)

type taskRef struct {
	Project string `json:"project"`
	Task    string `json:"task"`
	Date    string `json:"date,omitempty"`
}

// facts — данные для дайджеста. Их считает код, а не модель, чтобы в дайджест
// не попало то, чего не было.
type facts struct {
	Done     []taskRef      `json:"done"`
	Added    []taskRef      `json:"added_still_open"`
	Paused   []taskRef      `json:"paused"`
	Reopened []taskRef      `json:"reopened"`
	High     []taskRef      `json:"open_high_priority"`
	Oldest   []taskRef      `json:"oldest_open"` // не больше пяти
	Open     map[string]int `json:"open_count_by_project"`
}

func (f *facts) changed() bool {
	return len(f.Done)+len(f.Added)+len(f.Paused)+len(f.Reopened) > 0
}

// collect сравнивает текущие задачи со снимком old и возвращает новый снимок.
func collect(st storage.Storage, old map[string]map[string]string) (*facts, map[string]map[string]string, error) {
	projects, err := st.List()
	if err != nil {
		return nil, nil, err
	}
	f := &facts{Open: map[string]int{}}
	snapshot := map[string]map[string]string{}

	for _, p := range projects {
		content, err := st.Read(p.ID)
		if err != nil {
			return nil, nil, err
		}
		entries, err := storage.ParseLog(content)
		if err != nil {
			return nil, nil, err
		}
		now := map[string]string{}
		ticketKey := storage.TicketKey(content)
		for _, e := range entries {
			key := taskKey(e.Raw)
			now[key] = e.Status
			ref := taskRef{p.ID, key, e.Date}

			before, known := old[p.ID][key]
			if !known {
				// Задаче могли выдать номер после прошлого снимка — это не новая задача.
				_, text := storage.SplitTicket(key, ticketKey)
				before, known = old[p.ID][text]
			}
			if before != e.Status {
				switch {
				case e.Status == "done":
					f.Done = append(f.Done, ref)
				case e.Status == "paused":
					f.Paused = append(f.Paused, ref)
				case known:
					f.Reopened = append(f.Reopened, ref)
				default:
					f.Added = append(f.Added, ref)
				}
			}
			if e.Status == "open" {
				f.Open[p.ID]++
				if e.Priority == "high" {
					f.High = append(f.High, ref)
				}
				if e.Date != "" {
					f.Oldest = append(f.Oldest, ref)
				}
			}
		}
		snapshot[p.ID] = now
	}

	sort.SliceStable(f.Oldest, func(i, j int) bool { return f.Oldest[i].Date < f.Oldest[j].Date })
	if len(f.Oldest) > 5 {
		f.Oldest = f.Oldest[:5]
	}
	return f, snapshot, nil
}

// plain — дайджест без модели: для дней без событий и на случай сбоя API.
func (f *facts) plain() string {
	var b strings.Builder
	section := func(title string, refs []taskRef) {
		if len(refs) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s\n", title)
		for _, r := range refs {
			fmt.Fprintf(&b, "• %s: %s\n", r.Project, r.Task)
		}
	}
	if !f.changed() {
		b.WriteString("Изменений в задачах не было.\n")
	}
	section("✅ Сделано", f.Done)
	section("➕ Добавлено", f.Added)
	section("⏸ Отложено", f.Paused)
	section("↩️ Открыто заново", f.Reopened)
	section("🔥 Важное в работе", f.High)

	total := 0
	for _, n := range f.Open {
		total += n
	}
	fmt.Fprintf(&b, "\nОткрытых задач: %d", total)
	return strings.TrimSpace(b.String())
}
