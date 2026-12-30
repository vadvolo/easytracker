package agent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// keepEvents — сколько хранить историю переписки и действий.
const keepEvents = 48 * time.Hour

type event struct {
	Time time.Time `json:"time"`
	Kind string    `json:"kind"` // "message" | "action" | "reply" | "commit" | "pr"
	Text string    `json:"text"`
}

// state — всё, что бот помнит между перезапусками. Лежит в одном JSON-файле.
type state struct {
	LastUpdateID int64     `json:"last_update_id"`
	LastDigest   time.Time `json:"last_digest"`
	// Snapshot — статусы задач на момент последнего дайджеста:
	// проект → текст задачи → статус. Из разницы видно, что сделано за день,
	// в том числе руками в редакторе.
	Snapshot    map[string]map[string]string `json:"snapshot"`
	SeenCommits map[string][]string          `json:"seen_commits"` // путь репозитория → хеши
	// SeenPRs — последнее известное состояние PR: репозиторий → номер → состояние.
	SeenPRs map[string]map[int]string `json:"seen_prs"`
	Pending map[int64]string          `json:"pending"` // недоставленные дайджесты
	Events  []event                   `json:"events"`
}

func loadState(path string) (*state, error) {
	s := &state{}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	}
	if s.SeenCommits == nil {
		s.SeenCommits = map[string][]string{}
	}
	if s.SeenPRs == nil {
		s.SeenPRs = map[string]map[int]string{}
	}
	if s.Pending == nil {
		s.Pending = map[int64]string{}
	}
	return s, nil
}

func (s *state) save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *state) log(now time.Time, kind, text string) {
	i := 0
	for i < len(s.Events) && now.Sub(s.Events[i].Time) > keepEvents {
		i++
	}
	s.Events = append(s.Events[i:], event{now, kind, text})
}

func (s *state) since(t time.Time) []event {
	out := []event{}
	for _, e := range s.Events {
		if e.Time.After(t) {
			out = append(out, e)
		}
	}
	return out
}
