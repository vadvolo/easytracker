package agent

import (
	"context"
	"fmt"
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
	if repo.github() != "" {
		return a.githubCommits(ctx, repo)
	}
	return recentCommits(ctx, repo)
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
