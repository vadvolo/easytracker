package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	checkTimeout   = 30 * time.Second
	maxCheckOutput = 8000
	sshFailed      = 255 // код, которым ssh сообщает об ошибке соединения
)

// Host — машина, за которой следит бот.
type Host struct {
	Name        string            `json:"name"`
	SSH         string            `json:"ssh"` // user@address; пусто — сама машина с ботом
	Port        int               `json:"port"`
	Description string            `json:"description"`
	Project     string            `json:"project"`
	Checks      map[string]string `json:"checks"` // название → команда
}

// defaultChecks есть у каждого хоста. Проверку можно заменить, задав свою с
// тем же названием, или убрать, задав пустую команду.
var defaultChecks = map[string]string{
	"load":            "uptime; free -m",
	"disk":            "df -h -x tmpfs -x devtmpfs -x overlay -x squashfs",
	"failed_services": "systemctl list-units --failed --no-pager --plain",
	"docker":          `if command -v docker >/dev/null; then docker ps -a --format "{{.Names}}\t{{.Image}}\t{{.Status}}"; else echo "docker is not installed"; fi`,
}

var sshTargetRegex = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._@:-]*$`)

// loadHosts читает конфиг вида {"checks": {...}, "hosts": [...]}, где checks
// верхнего уровня относятся ко всем хостам.
func loadHosts(path string) ([]Host, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Checks map[string]string `json:"checks"`
		Hosts  []Host            `json:"hosts"`
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	for i := range cfg.Hosts {
		h := &cfg.Hosts[i]
		if h.Name == "" || seen[h.Name] {
			return nil, fmt.Errorf("host %d: name is empty or repeated", i+1)
		}
		seen[h.Name] = true
		if h.SSH != "" && !sshTargetRegex.MatchString(h.SSH) {
			return nil, fmt.Errorf("host %s: ssh must look like user@address", h.Name)
		}
		checks := map[string]string{}
		for _, set := range []map[string]string{defaultChecks, cfg.Checks, h.Checks} {
			for name, cmd := range set {
				if checks[name] = cmd; cmd == "" {
					delete(checks, name)
				}
			}
		}
		h.Checks = checks
	}
	return cfg.Hosts, nil
}

func (h Host) checkNames() []string {
	names := make([]string, 0, len(h.Checks))
	for name := range h.Checks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type checkResult struct {
	Host   string `json:"host"`
	Check  string `json:"check"`
	Exit   int    `json:"exit_code"`
	Output string `json:"output"`
}

// runCheck выполняет команду из конфига. Текст команды никогда не приходит от
// модели: она выбирает только название.
func (a *Agent) runCheck(ctx context.Context, h Host, name string) (checkResult, error) {
	res := checkResult{Host: h.Name, Check: name}
	command, ok := h.Checks[name]
	if !ok {
		return res, fmt.Errorf("host %s has no check %q, available: %s", h.Name, name, strings.Join(h.checkNames(), ", "))
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	var cmd *exec.Cmd
	if h.SSH == "" {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	} else {
		known := filepath.Join(filepath.Dir(a.cfg.StateFile), "known_hosts")
		args := []string{"-n", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ClearAllForwardings=yes",
			"-o", "LogLevel=ERROR",
			// Ключ хоста запоминается при первом входе; если он сменится, ssh откажет.
			"-o", "StrictHostKeyChecking=accept-new", "-o", `UserKnownHostsFile="` + known + `"`}
		if a.cfg.SSHKey != "" {
			args = append(args, "-i", a.cfg.SSHKey, "-o", "IdentitiesOnly=yes")
		}
		if h.Port != 0 {
			args = append(args, "-p", fmt.Sprint(h.Port))
		}
		cmd = exec.CommandContext(ctx, "ssh", append(args, "--", h.SSH, command)...)
	}
	// В окружении сервиса лежат токены, командам они не нужны.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LC_ALL=C.UTF-8"}
	cmd.WaitDelay = time.Second

	out, err := cmd.CombinedOutput()
	res.Output = strings.TrimSpace(strings.ToValidUTF8(string(out), "?"))
	if len(res.Output) > maxCheckOutput {
		// Конец важнее: в логах там последние события.
		res.Output = fmt.Sprintf("[first %d bytes omitted]\n", len(res.Output)-maxCheckOutput) +
			strings.ToValidUTF8(res.Output[len(res.Output)-maxCheckOutput:], "")
	}
	var ee *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		res.Exit = -1
		res.Output += "\n[stopped: no result in " + checkTimeout.String() + "]"
	case errors.As(err, &ee):
		res.Exit = ee.ExitCode()
	case err != nil:
		return res, err
	}
	return res, nil
}

// hostReport выполняет все проверки на всех хостах, хосты — параллельно.
func (a *Agent) hostReport(ctx context.Context) []checkResult {
	byHost := make([][]checkResult, len(a.cfg.Hosts))
	var wg sync.WaitGroup
	for i, h := range a.cfg.Hosts {
		wg.Add(1)
		go func(i int, h Host) {
			defer wg.Done()
			for _, name := range h.checkNames() {
				res, err := a.runCheck(ctx, h, name)
				if err != nil {
					res.Exit, res.Output = -1, err.Error()
				}
				byHost[i] = append(byHost[i], res)
				if h.SSH != "" && (res.Exit == sshFailed || res.Exit == -1) {
					break // хост недоступен, остальные проверки ждать незачем
				}
			}
		}(i, h)
	}
	wg.Wait()
	out := []checkResult{}
	for _, r := range byHost {
		out = append(out, r...)
	}
	return out
}

func (a *Agent) hostTools(ctx context.Context) []tool {
	if len(a.cfg.Hosts) == 0 {
		return nil
	}
	names := []string{}
	for _, h := range a.cfg.Hosts {
		names = append(names, h.Name)
	}
	return []tool{{
		Name:        "check_host",
		Description: "Run one of the checks configured for a host and get its output. Only the checks listed for that host exist; arbitrary commands are not possible.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"host":  map[string]any{"type": "string", "enum": names},
				"check": map[string]any{"type": "string", "description": "Check name"},
			},
			"required": []string{"host", "check"}, "additionalProperties": false,
		},
		run: func(input json.RawMessage) (string, error) {
			var in struct {
				Host  string `json:"host"`
				Check string `json:"check"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return "", err
			}
			for _, h := range a.cfg.Hosts {
				if h.Name == in.Host {
					res, err := a.runCheck(ctx, h, in.Check)
					if err != nil {
						return "", err
					}
					return toJSON(res), nil
				}
			}
			return "", fmt.Errorf("host %q is not configured", in.Host)
		},
	}}
}

// sources описывает модели, куда она может заглянуть.
func (a *Agent) sources() string {
	type repoInfo struct {
		Project string `json:"project"`
		Repo    string `json:"repo"`
	}
	type hostInfo struct {
		Name        string            `json:"name"`
		Description string            `json:"description,omitempty"`
		Project     string            `json:"project,omitempty"`
		Checks      map[string]string `json:"checks"`
	}
	repos, hosts := []repoInfo{}, []hostInfo{}
	for _, r := range a.githubRepos() {
		repos = append(repos, repoInfo{r.Project, r.github()})
	}
	for _, h := range a.cfg.Hosts {
		hosts = append(hosts, hostInfo{h.Name, h.Description, h.Project, h.Checks})
	}
	return "GitHub repositories:\n" + toJSON(repos) + "\n\nHosts:\n" + toJSON(hosts)
}
