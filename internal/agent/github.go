package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const githubPrefix = "github:"

// maxDigestPRs — по скольким открытым PR собирать подробности в дайджест.
const maxDigestPRs = 20

type pullRequest struct {
	Project string `json:"project"`
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	State   string `json:"state"` // "open" | "draft" | "merged" | "closed"
	Author  string `json:"author"`
	Branch  string `json:"branch"`
	Created string `json:"created"`
	Updated string `json:"updated"`
	Body    string `json:"body,omitempty"`

	// Заполняется только в подробностях.
	Reviews   []string `json:"reviews,omitempty"`
	CI        []string `json:"ci,omitempty"`
	Mergeable string   `json:"mergeable_state,omitempty"`
	Size      string   `json:"size,omitempty"`

	sha string
}

type ghPull struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	Draft     bool       `json:"draft"`
	Body      string     `json:"body"`
	MergedAt  *time.Time `json:"merged_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	MergeableState string `json:"mergeable_state"`
	Additions      int    `json:"additions"`
	Deletions      int    `json:"deletions"`
	ChangedFiles   int    `json:"changed_files"`
}

func (a *Agent) toPR(repo Repo, p ghPull) pullRequest {
	state := p.State
	switch {
	case p.MergedAt != nil:
		state = "merged"
	case state == "open" && p.Draft:
		state = "draft"
	}
	return pullRequest{
		Project: repo.Project, Repo: repo.github(), Number: p.Number, Title: p.Title, State: state,
		Author: p.User.Login, Branch: p.Head.Ref, sha: p.Head.SHA,
		Created: a.stamp(p.CreatedAt.Unix()), Updated: a.stamp(p.UpdatedAt.Unix()),
	}
}

// github возвращает "owner/repo" или "", если репозиторий локальный.
func (r Repo) github() string {
	if name := strings.TrimPrefix(r.Path, githubPrefix); name != r.Path {
		return name
	}
	return ""
}

func (a *Agent) githubRepos() []Repo {
	var out []Repo
	for _, r := range a.cfg.Repos {
		if r.github() != "" {
			out = append(out, r)
		}
	}
	return out
}

func (a *Agent) githubGet(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.githubURL+"/repos/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if a.cfg.GitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.GitHubToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github: HTTP %d for %s (check AGENT_GITHUB_TOKEN and its permissions)", resp.StatusCode, path)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// githubCommits возвращает коммиты основной ветки за последнюю неделю, старые первыми.
func (a *Agent) githubCommits(ctx context.Context, repo Repo) ([]commit, error) {
	const perPage = 100
	since := url.QueryEscape(a.now().Add(-7 * 24 * time.Hour).UTC().Format(time.RFC3339))
	var commits []commit
	for page := 1; ; page++ {
		var items []struct {
			SHA    string `json:"sha"`
			Commit struct {
				Message string `json:"message"`
				Author  struct {
					Name string `json:"name"`
				} `json:"author"`
			} `json:"commit"`
			Parents []struct{} `json:"parents"`
		}
		err := a.githubGet(ctx, fmt.Sprintf("%s/commits?since=%s&per_page=%d&page=%d", repo.github(), since, perPage, page), &items)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if len(it.Parents) < 2 { // без мержей
				commits = append(commits, commit{repo.Project, it.SHA, it.Commit.Author.Name, it.Commit.Message})
			}
		}
		if len(items) < perPage {
			break
		}
	}
	for i, j := 0, len(commits)-1; i < j; i, j = i+1, j-1 {
		commits[i], commits[j] = commits[j], commits[i]
	}
	return commits, nil
}

// pulls возвращает до 100 последних обновлявшихся PR, свежие первыми.
func (a *Agent) pulls(ctx context.Context, repo Repo) ([]pullRequest, error) {
	var items []ghPull
	if err := a.githubGet(ctx, repo.github()+"/pulls?state=all&sort=updated&direction=desc&per_page=100", &items); err != nil {
		return nil, err
	}
	out := make([]pullRequest, 0, len(items))
	for _, p := range items {
		pr := a.toPR(repo, p)
		pr.Body = p.Body
		out = append(out, pr)
	}
	return out, nil
}

// pull возвращает PR с ревью, CI и готовностью к мержу. Если части данных
// недоступны (например, у токена нет прав), об этом сказано в самих данных.
func (a *Agent) pull(ctx context.Context, repo Repo, number int) (*pullRequest, error) {
	name := repo.github()
	var p ghPull
	if err := a.githubGet(ctx, fmt.Sprintf("%s/pulls/%d", name, number), &p); err != nil {
		return nil, err
	}
	pr := a.toPR(repo, p)
	pr.Body, pr.Mergeable = p.Body, p.MergeableState
	pr.Size = fmt.Sprintf("+%d -%d in %d files", p.Additions, p.Deletions, p.ChangedFiles)

	var reviews []struct {
		State string `json:"state"`
		User  struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := a.githubGet(ctx, fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", name, number), &reviews); err != nil {
		pr.Reviews = []string{"unknown: " + err.Error()}
	}
	// Важен последний вердикт каждого; комментарий прежнего вердикта не отменяет.
	verdict, order := map[string]string{}, []string{}
	for _, r := range reviews {
		old, seen := verdict[r.User.Login]
		if !seen {
			order = append(order, r.User.Login)
		}
		if !seen || old == "COMMENTED" || r.State != "COMMENTED" {
			verdict[r.User.Login] = r.State
		}
	}
	for _, u := range order {
		pr.Reviews = append(pr.Reviews, u+": "+strings.ToLower(verdict[u]))
	}

	// Через Actions, а не Checks: права Checks нет у fine-grained токенов.
	var runs struct {
		Runs []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	if err := a.githubGet(ctx, fmt.Sprintf("%s/actions/runs?head_sha=%s&per_page=100", name, pr.sha), &runs); err != nil {
		pr.CI = append(pr.CI, "GitHub Actions unknown: "+err.Error())
	}
	for _, r := range runs.Runs {
		result := r.Conclusion
		if result == "" {
			result = r.Status
		}
		pr.CI = append(pr.CI, r.Name+": "+result)
	}
	var status struct {
		Statuses []struct {
			Context string `json:"context"`
			State   string `json:"state"`
		} `json:"statuses"`
	}
	if err := a.githubGet(ctx, fmt.Sprintf("%s/commits/%s/status", name, pr.sha), &status); err != nil {
		pr.CI = append(pr.CI, "commit statuses unknown: "+err.Error())
	}
	for _, s := range status.Statuses {
		pr.CI = append(pr.CI, s.Context+": "+s.State)
	}
	return &pr, nil
}

// openPulls — открытые PR с подробностями для дайджеста.
func (a *Agent) openPulls(ctx context.Context) []any {
	out := []any{}
	for _, repo := range a.githubRepos() {
		list, err := a.pulls(ctx, repo)
		if err != nil {
			log.Printf("agent: %v", err)
			out = append(out, repo.github()+": unavailable, "+err.Error())
			continue
		}
		for _, p := range list {
			if p.State != "open" && p.State != "draft" {
				continue
			}
			if len(out) == maxDigestPRs {
				return append(out, "more open pull requests are not listed")
			}
			full, err := a.pull(ctx, repo, p.Number)
			if err != nil {
				log.Printf("agent: %v", err)
				short := p
				full = &short
			}
			full.Body = ""
			out = append(out, full)
		}
	}
	return out
}

func (a *Agent) githubTools(ctx context.Context) []tool {
	names := []string{}
	repos := map[string]Repo{}
	for _, r := range a.githubRepos() {
		if _, ok := repos[r.github()]; !ok {
			names = append(names, r.github())
			repos[r.github()] = r
		}
	}
	if len(names) == 0 {
		return nil
	}
	repoProp := map[string]any{"type": "string", "enum": names}
	find := func(name string) (Repo, error) {
		r, ok := repos[name]
		if !ok {
			return r, fmt.Errorf("repository %q is not configured", name)
		}
		return r, nil
	}

	return []tool{
		{
			Name:        "list_pull_requests",
			Description: "List a repository's open pull requests and those merged or closed recently (up to 100, latest activity first).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"repo": repoProp}, "required": []string{"repo"}, "additionalProperties": false},
			run: func(input json.RawMessage) (string, error) {
				var in struct {
					Repo string `json:"repo"`
				}
				if err := json.Unmarshal(input, &in); err != nil {
					return "", err
				}
				repo, err := find(in.Repo)
				if err != nil {
					return "", err
				}
				list, err := a.pulls(ctx, repo)
				if err != nil {
					return "", err
				}
				for i := range list {
					list[i].Body = ""
				}
				return toJSON(list), nil
			},
		},
		{
			Name:        "get_pull_request",
			Description: "Get the progress of one pull request: state, description, reviews, CI results and whether it can be merged.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"repo": repoProp, "number": map[string]any{"type": "integer"}}, "required": []string{"repo", "number"}, "additionalProperties": false},
			run: func(input json.RawMessage) (string, error) {
				var in struct {
					Repo   string `json:"repo"`
					Number int    `json:"number"`
				}
				if err := json.Unmarshal(input, &in); err != nil {
					return "", err
				}
				repo, err := find(in.Repo)
				if err != nil {
					return "", err
				}
				pr, err := a.pull(ctx, repo, in.Number)
				if err != nil {
					return "", err
				}
				return toJSON(pr), nil
			},
		},
	}
}
