package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
	if !strings.Contains(got, "## 2025-06-12\n\n- [ ] SITE-1 Сделать страницу оплаты #pay\n  > просит Иван") {
		t.Errorf("file:\n%s", got)
	}
	if len(f.sent) != 1 || f.sent[0] != "➕ site: SITE-1 Сделать страницу оплаты #pay" {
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

func fakeGitHub(t *testing.T, f *fixture, routes map[string]string) {
	t.Helper()
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[strings.TrimPrefix(r.URL.Path, "/repos/me/site/")]
		if !ok || r.Header.Get("Authorization") != "Bearer gh" {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, body)
	}))
	t.Cleanup(gh.Close)
	f.cfg.githubURL, f.cfg.GitHubToken = gh.URL, "gh"
}

func TestGitHubCommits(t *testing.T) {
	f := newFixture(t)
	fakeGitHub(t, f, map[string]string{"commits": `[{"sha":"m","parents":[{},{}],"commit":{"message":"merge"}},
		{"sha":"b","parents":[{}],"commit":{"message":"second","author":{"name":"T"}}},
		{"sha":"a","parents":[{}],"commit":{"message":"first","author":{"name":"T"}}}]`})
	got, err := f.commits(context.Background(), Repo{"site", "github:me/site"})
	if err != nil || len(got) != 2 || got[0] != (commit{"site", "a", "T", "first"}) || got[1].Hash != "b" {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := f.commits(context.Background(), Repo{"site", "github:me/none"}); err == nil {
		t.Error("404 is not an error")
	}
}

func TestPullRequestProgress(t *testing.T) {
	f := newFixture(t, Repo{"site", "github:me/site"})
	ctx := context.Background()
	open := `{"number":3,"title":"Форма","state":"open","user":{"login":"iv"},"head":{"ref":"form","sha":"abc"},"mergeable_state":"blocked"}`
	routes := map[string]string{
		"commits": `[]`,
		"pulls":   "[" + open + "]",
		"pulls/3": open,
		"pulls/3/reviews": `[{"state":"CHANGES_REQUESTED","user":{"login":"a"}},{"state":"COMMENTED","user":{"login":"a"}},
			{"state":"COMMENTED","user":{"login":"b"}},{"state":"APPROVED","user":{"login":"b"}}]`,
		"actions/runs": `{"workflow_runs":[{"name":"CI","status":"completed","conclusion":"failure"},{"name":"Lint","status":"queued","conclusion":null}]}`,
	}
	fakeGitHub(t, f, routes)

	pr, err := f.pull(ctx, f.cfg.Repos[0], 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(pr.Reviews, ","); got != "a: changes_requested,b: approved" {
		t.Errorf("reviews = %s", got)
	}
	if len(pr.CI) != 3 || pr.CI[0] != "CI: failure" || pr.CI[1] != "Lint: queued" || !strings.Contains(pr.CI[2], "unknown") {
		t.Errorf("ci = %q", pr.CI)
	}
	if out, err := f.githubTools(ctx)[1].run(json.RawMessage(`{"repo":"me/other","number":1}`)); err == nil {
		t.Errorf("read a repository that is not configured: %s", out)
	}

	// Первый просмотр только запоминает, мерж закрывает задачу, повтор ничего не делает.
	if f.review(ctx); len(f.requests) != 0 {
		t.Fatal("known PRs were reviewed")
	}
	routes["pulls"] = `[` + strings.Replace(strings.Replace(open, `"open"`, `"closed"`, 1), `{`, `{"merged_at":"2025-06-12T11:00:00Z",`, 1) + `]`
	f.replies = []string{
		toolCall("set_task_status", `{"project_id":"site","line":5,"task":"- [ ] Починить форму !high","status":"done","note":"PR #3"}`),
		final(""),
	}
	if actions := f.review(ctx); len(actions) != 1 || !strings.Contains(f.requests[0], "merged_pull_requests") {
		t.Fatalf("actions = %q", actions)
	}
	if f.review(ctx); len(f.requests) != 2 {
		t.Error("the same merge was reviewed twice")
	}

	// Без доступа к PR коммиты всё равно разбираются.
	delete(routes, "pulls")
	routes["commits"] = `[{"sha":"c1","parents":[{}],"commit":{"message":"логотип"}}]`
	f.replies = []string{final("")}
	if f.review(ctx); len(f.requests) != 3 || !strings.Contains(f.requests[2], "логотип") {
		t.Error("commits were skipped when pull requests are unavailable")
	}
}

func TestLoadHosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts.json")
	load := func(s string) ([]Host, error) {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		return loadHosts(path)
	}
	hosts, err := load(`{"checks":{"err":"e"},"hosts":[{"name":"a"},{"name":"b","ssh":"u@1.2.3.4","checks":{"docker":"","err":"own"}}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(hosts[1].checkNames(), ","); got != "disk,err,failed_services,load" || hosts[1].Checks["err"] != "own" || hosts[0].Checks["err"] != "e" {
		t.Errorf("checks = %s, %v", got, hosts)
	}
	for _, bad := range []string{`{"hosts":[{"name":""}]}`, `{"hosts":[{"name":"a"},{"name":"a"}]}`,
		`{"hosts":[{"name":"a","ssh":"-oProxyCommand=x"}]}`, `{"hosts":[{"name":"a","sssh":"u@h"}]}`, `{`} {
		if _, err := load(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestHostChecks(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "SECRET")
	f := newFixture(t)
	f.cfg.Hosts = []Host{{Name: "local", Checks: map[string]string{
		"env": "env", "fail": "echo oops >&2; exit 3", "long": "yes | head -c 20000; echo END"}}}
	ctx := context.Background()
	run := f.hostTools(ctx)[0].run

	if out, err := run(json.RawMessage(`{"host":"local","check":"env"}`)); err != nil || strings.Contains(out, "SECRET") {
		t.Errorf("out = %s, err = %v", out, err)
	}
	for _, in := range []string{`{"host":"local","check":"rm -rf /"}`, `{"host":"other","check":"env"}`} {
		if out, err := run(json.RawMessage(in)); err == nil {
			t.Errorf("%s was run: %s", in, out)
		}
	}
	res := f.hostReport(ctx)
	if len(res) != 3 || res[1].Exit != 3 || res[1].Output != "oops" || len(res[2].Output) > maxCheckOutput+100 || !strings.HasSuffix(res[2].Output, "END") {
		t.Errorf("report = %+v", res)
	}
}

// Нумерация старых задач не должна выглядеть в дайджесте как новые задачи.
func TestDigestIgnoresNumbering(t *testing.T) {
	f := newFixture(t)
	_, before, err := collect(f.st, nil)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := f.st.Read("site")
	f.st.Write("site", storage.AssignTickets(content, "SITE"))
	facts, after, err := collect(f.st, before)
	if err != nil || facts.changed() || after["site"]["SITE-1 Починить форму !high"] != "open" {
		t.Errorf("facts = %+v, snapshot = %v, err = %v", facts, after, err)
	}
}
