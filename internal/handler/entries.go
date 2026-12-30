package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"

	"easytracker/internal/storage"
)

func (h *Handler) GetProjectEntries(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	content, err := h.storage.Read(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to read project", http.StatusInternalServerError)
		}
		return
	}

	entries, err := storage.ParseLog(content)
	if err != nil {
		h.writeError(w, "Failed to parse project entries", http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, entries)
}

func (h *Handler) RenderProject(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	var content string

	// Если это POST запрос, читаем content из тела запроса
	if r.Method == http.MethodPost {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			h.writeError(w, "Failed to read request body", http.StatusBadRequest)
			return
		}

		contentType := r.Header.Get("Content-Type")

		if strings.Contains(contentType, "text/plain") {
			// Если содержимое plain text, используем как есть
			content = string(body)
		} else if strings.Contains(contentType, "application/json") {
			// Если JSON, парсим его
			var req struct {
				Content string `json:"content"`
			}

			if err := json.Unmarshal(body, &req); err != nil {
				h.writeError(w, "Invalid JSON", http.StatusBadRequest)
				return
			}
			content = req.Content
		} else {
			// По умолчанию считаем plain text
			content = string(body)
		}
	} else {
		// Иначе читаем из файла
		var err error
		content, err = h.storage.Read(id)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				h.writeError(w, "Project not found", http.StatusNotFound)
			} else {
				h.writeError(w, "Failed to read project", http.StatusInternalServerError)
			}
			return
		}
	}

	// Рендерим Markdown в HTML
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(content), &buf); err != nil {
		h.writeError(w, "Failed to render markdown", http.StatusInternalServerError)
		return
	}

	// Преобразуем чекбоксы в интерактивные элементы
	html := h.processCheckboxes(buf.String(), id)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(html))
}

func (h *Handler) AddProjectEntry(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	var req struct {
		Text string `json:"text"`
		Date string `json:"date,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Text) == "" {
		h.writeError(w, "Entry text is required", http.StatusBadRequest)
		return
	}

	// Используем сегодняшнюю дату если не указана
	date := req.Date
	if date == "" {
		date = storage.GetTodayDate()
	}

	ticket := ""
	key, err := storage.SuggestTicketKey(h.storage, id)
	if err == nil {
		err = h.storage.Update(id, func(content string) (updated string, _ error) {
			updated, ticket = storage.AddTask(content, date, strings.TrimSpace(req.Text), key)
			return updated, nil
		})
	}
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to update project", http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"ticket": ticket})
}

// processCheckboxes преобразует HTML чекбоксы в интерактивные элементы
func (h *Handler) processCheckboxes(html, projectID string) string {
	// Простой подход: находим все <li>[status] text и заменяем на интерактивные чекбоксы
	// Это работает для всех уровней вложенности
	taskPattern := regexp.MustCompile(`<li>\[([ x~])\] ([^\n<]+)`)

	counter := 0
	result := taskPattern.ReplaceAllStringFunc(html, func(match string) string {
		counter++

		// Извлекаем состояние чекбокса и текст задачи
		matches := taskPattern.FindStringSubmatch(match)
		if len(matches) != 3 {
			return match
		}

		status := strings.TrimSpace(matches[1])
		taskText := strings.TrimSpace(matches[2])

		// Определяем состояние чекбокса
		checked := ""
		cssClass := "task-open"

		switch status {
		case "x":
			checked = "checked"
			cssClass = "task-done"
		case "~":
			cssClass = "task-paused"
		}

		// Генерируем HTML с интерактивным чекбоксом (только заменяем начало <li>)
		return `<li class="` + cssClass + `">
			<input type="checkbox" 
				   class="task-checkbox" 
				   data-project="` + projectID + `" 
				   data-task-id="` + string(rune(counter)) + `" 
				   ` + checked + `
				   onchange="window.app.toggleTask(this)">
			<span class="task-text">` + taskText + `</span>`
	})

	return result
}
