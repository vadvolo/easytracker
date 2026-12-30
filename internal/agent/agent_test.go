package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"easytracker/internal/config"
	"easytracker/internal/storage"
)

// fixture — агент с поддельными Telegram и Claude.
type fixture struct {
	*Agent
	st       *storage.FileStorage
	mu       sync.Mutex
	sent     []string
	updates  []string // JSON обновлений, отдаются по мере подтверждения offset
	replies  []string // ответы Claude по очереди
	requests []string
	clock    time.Time
}

func newFixture(t *testing.T, repos ...Repo) *fixture {
	t.Helper()
	f := &fixture{clock: time.Date(2025, 6, 12, 12, 0, 0, 0, time.UTC)}

	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var in struct {
			Offset int64  `json:"offset"`
			Text   string `json:"text"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		switch {
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			var out []string
			for _, u := range f.updates {
				var up tgUpdate
				json.Unmarshal([]byte(u), &up)
				if up.ID >= in.Offset {
					out = append(out, u)
				}
			}
			io.WriteString(w, `{"ok":true,"result":[`+strings.Join(out, ",")+`]}`)
			return
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			f.sent = append(f.sent, in.Text)
		}
		io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	t.Cleanup(tg.Close)

	cl := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		f.requests = append(f.requests, string(body))
		if len(f.replies) == 0 {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"no scripted reply"}}`)
			return
		}
		io.WriteString(w, f.replies[0])
		f.replies = f.replies[1:]
	}))
	t.Cleanup(cl.Close)

	dir := t.TempDir()
	st, err := storage.NewFileStorage(&config.Config{DataDir: dir, Extensions: []string{".md"}})
	if err != nil {
		t.Fatal(err)
	}
	f.st = st
	if err := st.Write("site", "# Сайт\n\n## 2025-06-10\n\n- [ ] Починить форму !high\n- [ ] Обновить лого\n"); err != nil {
		t.Fatal(err)
	}
	f.Agent, err = New(Config{
		TelegramToken: "SECRET", AllowedUsers: []int64{7}, Model: "claude-opus-5-6", APIKey: "k",
		Location: time.UTC, DigestTime: 21 * time.Hour, ReviewEvery: time.Hour, Repos: repos,
		StateFile: filepath.Join(dir, ".easytracker", "agent.json"), telegramURL: tg.URL, claudeURL: cl.URL,
	}, st)
	if err != nil {
		t.Fatal(err)
	}
	f.now = func() time.Time { return f.clock }
	f.settle = time.Millisecond
	f.state.LastDigest = f.clock.Add(-time.Hour)
	return f
}

func toolCall(name, input string) string {
	return `{"stop_reason":"tool_use","content":[{"type":"thinking","thinking":"","signature":"sig"},{"type":"tool_use","id":"t1","name":"` + name + `","input":` + input + `}]}`
}

func final(text string) string {
	return `{"stop_reason":"end_turn","content":[{"type":"text","text":` + toJSON(text) + `}]}`
}

func (f *fixture) deliver(t *testing.T) {
	t.Helper()
	ups, err := f.receive(context.Background(), f.state.LastUpdateID+1)
	if err != nil {
		t.Fatal(err)
	}
	f.handle(context.Background(), ups)
}

const (
	own       = `{"update_id":1,"message":{"from":{"id":7},"chat":{"id":7,"type":"private"},"date":1749700000,"text":"это по сайту"}}`
	forwarded = `{"update_id":2,"message":{"from":{"id":7},"chat":{"id":7,"type":"private"},"date":1749700001,"caption":"Нужна страница оплаты","forward_origin":{"type":"user","date":1749600000,"sender_user":{"id":9,"first_name":"Иван"}}}}`
)

func TestForwardedMessageBecomesTask(t *testing.T) {
	f := newFixture(t)
	f.updates = []string{own, forwarded}
	f.replies = []string{
		toolCall("add_task", `{"project_id":"site","text":"- [ ] Сделать страницу\n оплаты #pay","note":"просит Иван"}`),
		final(""),
	}
	f.deliver(t)

	got, _ := f.st.Read("site")
	if !strings.Contains(got, "## 2025-06-12\n\n- [ ] Сделать страницу оплаты #pay\n  > просит Иван") {
		t.Errorf("file:\n%s", got)
	}
	if len(f.sent) != 1 || f.sent[0] != "➕ site: Сделать страницу оплаты #pay" {
		t.Errorf("sent = %q", f.sent)
	}
	// Комментарий и пересланное ушли одним запросом, блоки ответа вернулись как есть.
	if len(f.requests) != 2 || !strings.Contains(f.requests[0], "это по сайту") || !strings.Contains(f.requests[0], "Нужна страница оплаты") {
		t.Fatalf("requests = %q", f.requests)
	}
	if !strings.Contains(f.requests[1], `"signature":"sig"`) || !strings.Contains(f.requests[1], `"tool_use_id":"t1"`) {
		t.Errorf("history was not replayed: %s", f.requests[1])
	}
	if saved, err := loadState(f.cfg.StateFile); err != nil || saved.LastUpdateID != 2 {
		t.Errorf("state = %+v, %v", saved, err)
	}
}

func TestStrangerIsIgnored(t *testing.T) {
	f := newFixture(t)
	f.updates = []string{strings.Replace(own, `"from":{"id":7}`, `"from":{"id":8}`, 1)}
	f.deliver(t)
	if len(f.requests) != 0 || len(f.sent) != 1 || !strings.Contains(f.sent[0], "8") {
		t.Errorf("requests %q, sent %q", f.requests, f.sent)
	}
}

func TestFailureIsReported(t *testing.T) {
	f := newFixture(t)
	f.updates = []string{own}
	f.replies = []string{`{"stop_reason":"max_tokens","content":[{"type":"tool_use","id":"t","name":"add_task","input":{"project_id":"site","text":"обрывок"}}]}`}
	f.deliver(t)
	if got, _ := f.st.Read("site"); strings.Contains(got, "обрывок") {
		t.Error("ran a tool call from a truncated response")
	}
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "перешлите") {
		t.Errorf("sent = %q", f.sent)
	}
}

func TestToolsRejectUnknownProjects(t *testing.T) {
	f := newFixture(t)
	box := &toolbox{storage: f.st, now: f.clock}
	for _, id := range []string{"../evil", "nope", ""} {
		if _, err := box.addTask(json.RawMessage(`{"project_id":` + toJSON(id) + `,"text":"x"}`)); err == nil {
			t.Errorf("add_task accepted %q", id)
		}
	}
	if _, err := box.createProject(json.RawMessage(`{"project_id":"../evil","title":"x"}`)); err == nil {
		t.Error("create_project accepted a path")
	}
	if _, err := box.addTask(json.RawMessage(`{"project_id":"inbox","text":"x"}`)); err != nil {
		t.Errorf("inbox: %v", err)
	}
}

func TestReviewClosesByCommitsAndDigest(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", repo, "-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
	}
	git("init", "-q")
	git("commit", "-q", "--allow-empty", "-m", "старое")

	f := newFixture(t, Repo{"site", repo})
	ctx := context.Background()
	if f.review(ctx); len(f.requests) != 0 {
		t.Fatal("old commits were reviewed")
	}

	git("commit", "-q", "--allow-empty", "-m", "fix: форма")
	if f.review(ctx); len(f.state.SeenCommits[repo]) != 1 {
		t.Fatal("commit was marked as seen although the review failed")
	}
	f.replies = []string{
		toolCall("set_task_status", `{"project_id":"site","line":5,"task":"- [ ] Починить форму !high","status":"done","note":"abc123"}`),
		final(""),
	}
	actions := f.review(ctx)
	if len(actions) != 1 || actions[0] != "✅ site: Починить форму !high — abc123" {
		t.Fatalf("actions = %q", actions)
	}
	n := len(f.requests)
	if f.review(ctx); len(f.requests) != n {
		t.Error("the same commit was reviewed twice")
	}

	if f.digestDue(f.clock) {
		t.Error("digest is due at noon")
	}
	f.clock = f.clock.Add(10 * time.Hour)
	if !f.digestDue(f.clock) {
		t.Fatal("digest is not due at 22:00")
	}
	f.replies = []string{final("Починили форму")}
	f.dailyDigest(ctx)
	last := f.requests[len(f.requests)-1]
	if !strings.Contains(last, "Починить форму !high") || !strings.Contains(last, "fix: форма") {
		t.Errorf("digest request lacks facts: %s", last)
	}
	f.sendPending(ctx)
	if len(f.sent) != 1 || f.sent[0] != "📋 Дайджест за 12.06.2025\n\nПочинили форму" || len(f.state.Pending) != 0 {
		t.Errorf("sent = %q", f.sent)
	}
	if f.digestDue(f.clock) {
		t.Error("digest is due twice a day")
	}

	// Следующий день: ничего не случилось — модель не вызывается.
	f.clock = f.clock.Add(24 * time.Hour)
	n = len(f.requests)
	f.dailyDigest(ctx)
	if len(f.requests) != n || !strings.Contains(f.state.Pending[7], "Изменений в задачах не было") {
		t.Errorf("quiet day: %q", f.state.Pending[7])
	}
}

func TestDigestFallsBackToPlain(t *testing.T) {
	f := newFixture(t)
	// Задачу закрыли руками в редакторе.
	f.st.Write("site", "# Сайт\n\n- [x] Обновить лого\n- [ ] Починить форму !high\n")
	text, _, err := f.digest(context.Background())
	if err != nil || !strings.Contains(text, "✅ Сделано\n• site: Обновить лого") {
		t.Errorf("text = %q, err = %v", text, err)
	}
}

func TestTokenDoesNotLeak(t *testing.T) {
	tg := &telegram{"http://127.0.0.1:1", "SECRET", http.DefaultClient}
	if err := tg.send(context.Background(), 1, "x"); err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("err = %v", err)
	}
}

func TestSplitText(t *testing.T) {
	text := strings.Repeat("😀", 5) + "\n" + strings.Repeat("я", 25)
	parts := splitText(text, 12)
	if strings.Join(parts, "") != strings.ReplaceAll(text, "\n", "") || len(parts) != 4 {
		t.Errorf("parts = %q", parts)
	}
}

func TestGitHubCommits(t *testing.T) {
	f := newFixture(t)
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/me/site/commits" || r.URL.Query().Get("since") != "2025-06-05T12:00:00Z" || r.Header.Get("Authorization") != "Bearer gh" {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, `[{"sha":"m","parents":[{},{}],"commit":{"message":"merge"}},
			{"sha":"b","parents":[{}],"commit":{"message":"second","author":{"name":"T"}}},
			{"sha":"a","parents":[{}],"commit":{"message":"first","author":{"name":"T"}}}]`)
	}))
	defer gh.Close()
	f.cfg.githubURL, f.cfg.GitHubToken = gh.URL, "gh"

	got, err := f.commits(context.Background(), Repo{"site", "github:me/site"})
	if err != nil || len(got) != 2 || got[0] != (commit{"site", "a", "T", "first"}) || got[1].Hash != "b" {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := f.commits(context.Background(), Repo{"site", "github:me/none"}); err == nil {
		t.Error("404 is not an error")
	}
}
