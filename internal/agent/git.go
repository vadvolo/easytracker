package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

type commit struct {
	Project string `json:"project"`
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Message string `json:"message"`
}

func (a *Agent) commits(ctx context.Context, repo Repo) ([]commit, error) {
	if name := strings.TrimPrefix(repo.Path, "github:"); name != repo.Path {
		return a.githubCommits(ctx, repo.Project, name)
	}
	return recentCommits(ctx, repo)
}

// githubCommits возвращает коммиты основной ветки за последнюю неделю, старые первыми.
func (a *Agent) githubCommits(ctx context.Context, project, name string) ([]commit, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	const perPage = 100
	since := url.QueryEscape(a.now().Add(-7 * 24 * time.Hour).UTC().Format(time.RFC3339))
	var commits []commit
	for page := 1; ; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("%s/repos/%s/commits?since=%s&per_page=%d&page=%d", a.cfg.githubURL, name, since, perPage, page), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if a.cfg.GitHubToken != "" {
			req.Header.Set("Authorization", "Bearer "+a.cfg.GitHubToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("github: %w", err)
		}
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
		if resp.StatusCode == http.StatusOK {
			err = json.NewDecoder(resp.Body).Decode(&items)
		} else {
			err = fmt.Errorf("HTTP %d (a private repository needs AGENT_GITHUB_TOKEN)", resp.StatusCode)
		}
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("github commits of %s: %w", name, err)
		}
		for _, it := range items {
			if len(it.Parents) < 2 { // без мержей
				commits = append(commits, commit{project, it.SHA, it.Commit.Author.Name, it.Commit.Message})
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

// recentCommits возвращает коммиты всех веток за последнюю неделю, старые первыми.
func recentCommits(ctx context.Context, repo Repo) ([]commit, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "git", "-C", repo.Path, "log", "--branches", "--remotes", "HEAD",
		"--no-merges", "--reverse", "--since=7 days ago", "--format=%H%x1f%an%x1f%B%x1e").Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("git log in %s: %w", repo.Path, err)
	}

	var commits []commit
	for _, rec := range strings.Split(string(out), "\x1e") {
		f := strings.SplitN(strings.TrimSpace(rec), "\x1f", 3)
		if len(f) == 3 {
			commits = append(commits, commit{repo.Project, f[0], f[1], strings.TrimSpace(f[2])})
		}
	}
	return commits, nil
}
