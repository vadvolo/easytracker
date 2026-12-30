package agent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"easytracker/internal/model"
	"easytracker/internal/storage"
)

// inboxID — проект для задач, которым не нашлось подходящего места.
const inboxID = "inbox"

var projectIDRegex = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type projectInfo struct {
	ID    string `json:"id"`
	Key   string `json:"ticket_key,omitempty"`
	Title string `json:"title"`
	Open  int    `json:"open_tasks"`
}

type taskInfo struct {
	Line   int    `json:"line"`
	Task   string `json:"task"`
	Status string `json:"status"`
	Date   string `json:"date,omitempty"`
	Note   string `json:"note,omitempty"`
}

// toolbox — инструменты одного запуска агента. Намеренно нет удаления и
// перезаписи файлов: агент читает чужой текст, и любое его действие должно
// быть обратимым.
type toolbox struct {
	storage storage.Storage
	now     time.Time
	actions []string // что сделано, для ответа пользователю
}

func (b *toolbox) tools(canAdd bool) []tool {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	object := func(props map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
	}

	tools := []tool{
		{
			Name:        "list_tasks",
			Description: "List the open and paused tasks of a project. Set include_done to also get completed ones.",
			InputSchema: object(map[string]any{
				"project_id":   str("Project id"),
				"include_done": map[string]any{"type": "boolean"},
			}, "project_id"),
			run: b.listTasks,
		},
		{
			Name:        "set_task_status",
			Description: "Close, pause or reopen an existing task. Pass line and task exactly as list_tasks returned them.",
			InputSchema: object(map[string]any{
				"project_id": str("Project id"),
				"line":       map[string]any{"type": "integer"},
				"task":       str("The whole task line, including the checkbox"),
				"status":     map[string]any{"type": "string", "enum": []string{"open", "done", "paused"}},
				"note":       str("Optional one-line note to put under the task, e.g. the reason or the commit"),
			}, "project_id", "line", "task", "status"),
			run: b.setStatus,
		},
	}
	if !canAdd {
		return tools
	}
	return append(tools,
		tool{
			Name:        "add_task",
			Description: "Add an open task to a project under today's date. The project must exist, except \"inbox\", which is created when needed.",
			InputSchema: object(map[string]any{
				"project_id": str("Project id"),
				"text":       str("One line without the checkbox and ticket number, which is assigned automatically: what to do, then optional #tag @person !high|!med|!low. Tags and names must be latin letters, digits or underscore."),
				"note":       str("Optional one-line note: details, links, who asked and until when"),
			}, "project_id", "text"),
			run: b.addTask,
		},
		tool{
			Name:        "create_project",
			Description: "Create an empty project. Only when the user asked for a new project.",
			InputSchema: object(map[string]any{
				"project_id": str("Short id: lowercase latin letters, digits and hyphens"),
				"title":      str("Human-readable title, any language"),
			}, "project_id", "title"),
			run: b.createProject,
		})
}

func (b *toolbox) listTasks(input json.RawMessage) (string, error) {
	var in struct {
		ProjectID   string `json:"project_id"`
		IncludeDone bool   `json:"include_done"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	entries, err := b.entries(in.ProjectID)
	if err != nil {
		return "", err
	}
	tasks := []taskInfo{}
	for _, e := range entries {
		if e.Status != "done" || in.IncludeDone {
			tasks = append(tasks, toTaskInfo(e))
		}
	}
	return toJSON(tasks), nil
}

func (b *toolbox) addTask(input json.RawMessage) (string, error) {
	var in struct {
		ProjectID string `json:"project_id"`
		Text      string `json:"text"`
		Note      string `json:"note"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	text := strings.TrimSpace(strings.TrimPrefix(oneLine(in.Text), "- [ ]"))
	if text == "" {
		return "", fmt.Errorf("text is empty")
	}
	if err := b.requireProject(in.ProjectID); err != nil {
		if in.ProjectID != inboxID {
			return "", err
		}
		if err := b.storage.Write(inboxID, "# Inbox\n"); err != nil {
			return "", err
		}
	}

	entry := text
	if note := oneLine(in.Note); note != "" {
		entry += "\n  > " + note
	}
	key, err := storage.SuggestTicketKey(b.storage, in.ProjectID)
	if err != nil {
		return "", err
	}
	var ticket string
	err = b.storage.Update(in.ProjectID, func(content string) (updated string, _ error) {
		updated, ticket = storage.AddTask(content, b.now.Format("2006-01-02"), entry, key)
		return updated, nil
	})
	if err != nil {
		return "", err
	}
	b.actions = append(b.actions, fmt.Sprintf("➕ %s: %s %s", in.ProjectID, ticket, text))
	return "added as " + ticket, nil
}

func (b *toolbox) setStatus(input json.RawMessage) (string, error) {
	var in struct {
		ProjectID string `json:"project_id"`
		Line      int    `json:"line"`
		Task      string `json:"task"`
		Status    string `json:"status"`
		Note      string `json:"note"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	if err := b.requireProject(in.ProjectID); err != nil {
		return "", err
	}
	err := b.storage.Update(in.ProjectID, func(content string) (string, error) {
		return storage.SetTaskStatus(content, in.Line, in.Task, in.Status, in.Note)
	})
	if err != nil {
		return "", err
	}

	icon := map[string]string{"done": "✅", "paused": "⏸", "open": "↩️"}[in.Status]
	action := fmt.Sprintf("%s %s: %s", icon, in.ProjectID, taskKey(strings.TrimSpace(in.Task)))
	if note := oneLine(in.Note); note != "" {
		action += " — " + note
	}
	b.actions = append(b.actions, action)
	return "updated; line numbers below this task may have shifted", nil
}

func (b *toolbox) createProject(input json.RawMessage) (string, error) {
	var in struct {
		ProjectID string `json:"project_id"`
		Title     string `json:"title"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return "", err
	}
	title := oneLine(in.Title)
	if !projectIDRegex.MatchString(in.ProjectID) || title == "" {
		return "", fmt.Errorf("invalid project_id or empty title")
	}
	if b.requireProject(in.ProjectID) == nil {
		return "", fmt.Errorf("project %q already exists", in.ProjectID)
	}
	if err := b.storage.Write(in.ProjectID, "# "+title+"\n"); err != nil {
		return "", err
	}
	b.actions = append(b.actions, fmt.Sprintf("📁 Новый проект %s: %s", in.ProjectID, title))
	return "created", nil
}

// requireProject пропускает только существующие id: в storage id превращается
// в путь к файлу, поэтому произвольные строки от модели туда попадать не должны.
func (b *toolbox) requireProject(id string) error {
	projects, err := b.storage.List()
	if err != nil {
		return err
	}
	for _, p := range projects {
		if p.ID == id {
			return nil
		}
	}
	return fmt.Errorf("project %q does not exist", id)
}

func (b *toolbox) entries(id string) ([]model.Entry, error) {
	if err := b.requireProject(id); err != nil {
		return nil, err
	}
	content, err := b.storage.Read(id)
	if err != nil {
		return nil, err
	}
	return storage.ParseLog(content)
}

func toTaskInfo(e model.Entry) taskInfo {
	t := taskInfo{Task: e.Raw, Status: e.Status, Date: e.Date, Note: e.Note}
	fmt.Sscan(e.ID, &t.Line)
	return t
}

// taskKey — строка задачи без чекбокса "- [x] ".
func taskKey(raw string) string {
	if len(raw) < 6 {
		return raw
	}
	return raw[6:]
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func toJSON(v any) string {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err.Error()
	}
	return string(data)
}
