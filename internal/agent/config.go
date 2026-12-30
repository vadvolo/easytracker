// Package agent — Telegram-бот с Claude: заводит задачи из пересланных
// сообщений, закрывает сделанное по коммитам и раз в день шлёт дайджест.
package agent

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TelegramToken string
	AllowedUsers  []int64 // кому бот отвечает; пусто = никому
	APIKey        string
	Model         string
	DigestTime    time.Duration // смещение от полуночи
	Location      *time.Location
	ReviewEvery   time.Duration
	Repos         []Repo
	StateFile     string

	// Переопределяются в тестах.
	telegramURL string
	claudeURL   string
}

// Repo — локальный git-репозиторий, коммиты которого относятся к проекту.
type Repo struct {
	Project string
	Path    string
}

// Enabled сообщает, задан ли токен бота.
func Enabled() bool { return os.Getenv("TELEGRAM_BOT_TOKEN") != "" }

func LoadConfigFromEnv(stateFile string) (Config, error) {
	cfg := Config{
		TelegramToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		APIKey:        os.Getenv("CLAUDE_API_KEY"),
		Model:         env("AGENT_MODEL", "claude-opus-5-6"),
		Location:      time.Local,
		StateFile:     stateFile,
		telegramURL:   "https://api.telegram.org",
		claudeURL:     "https://api.anthropic.com",
	}
	if cfg.APIKey == "" {
		return cfg, fmt.Errorf("CLAUDE_API_KEY is required for the Telegram bot")
	}

	for _, s := range splitList(os.Getenv("TELEGRAM_ALLOWED_USERS")) {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			return cfg, fmt.Errorf("TELEGRAM_ALLOWED_USERS: %q is not a numeric user id", s)
		}
		cfg.AllowedUsers = append(cfg.AllowedUsers, id)
	}

	if tz := os.Getenv("AGENT_TZ"); tz != "" {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return cfg, fmt.Errorf("AGENT_TZ: %w", err)
		}
		cfg.Location = loc
	}

	at, err := time.Parse("15:04", env("DIGEST_TIME", "21:00"))
	if err != nil {
		return cfg, fmt.Errorf("DIGEST_TIME must be HH:MM: %w", err)
	}
	cfg.DigestTime = time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute

	cfg.ReviewEvery, err = time.ParseDuration(env("REVIEW_INTERVAL", "1h"))
	if err != nil || cfg.ReviewEvery < time.Minute {
		return cfg, fmt.Errorf("REVIEW_INTERVAL must be a duration of at least 1m, e.g. 1h")
	}

	for _, s := range splitList(os.Getenv("AGENT_REPOS")) {
		project, path, ok := strings.Cut(s, "=")
		if !ok || project == "" || path == "" {
			return cfg, fmt.Errorf("AGENT_REPOS: %q is not project-id=/path/to/repo", s)
		}
		cfg.Repos = append(cfg.Repos, Repo{Project: project, Path: path})
	}
	return cfg, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
