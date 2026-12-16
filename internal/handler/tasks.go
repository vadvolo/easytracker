package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"easytracker/internal/model"
	"easytracker/internal/storage"
)

func (h *Handler) GetTasksView(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	// Получаем параметры фильтрации
	toDate := strings.TrimSpace(r.URL.Query().Get("todate"))
	groupBy := strings.TrimSpace(r.URL.Query().Get("group"))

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

	// Фильтруем по дате если указан параметр todate
	if toDate != "" {
		entries = h.filterTasksByDate(entries, toDate)
	}

	// Группируем задачи если указан параметр group
	if groupBy == "status" {
		result := h.groupTasksByStatus(entries)
		h.writeJSON(w, map[string]interface{}{
			"grouped": true,
			"groups":  result,
			"total":   len(entries),
		})
		return
	}

	h.writeJSON(w, map[string]interface{}{
		"grouped": false,
		"tasks":   entries,
		"total":   len(entries),
	})
}

func (h *Handler) filterTasksByDate(entries []model.Entry, toDate string) []model.Entry {
	cutoffDate, err := h.parseToDate(toDate)
	if err != nil {
		// Если не удалось распарсить дату, возвращаем все задачи
		return entries
	}

	var filtered []model.Entry
	for _, entry := range entries {
		if entry.Date == "" {
			continue
		}

		// Парсим дату задачи в формате YYYY-MM-DD
		entryDate, err := time.Parse("2006-01-02", entry.Date)
		if err != nil {
			continue
		}

		// Включаем задачи до указанной даты включительно
		if entryDate.Before(cutoffDate) || entryDate.Equal(cutoffDate) {
			filtered = append(filtered, entry)
		}
	}

	return filtered
}

func (h *Handler) parseToDate(toDate string) (time.Time, error) {
	// Пробуем разные форматы
	formats := []string{
		"02-01-2006", // DD-MM-YYYY
		"01-2006",    // MM-YYYY
		"2006",       // YYYY
	}

	for _, format := range formats {
		if parsed, err := time.Parse(format, toDate); err == nil {
			switch format {
			case "01-2006":
				// Для MM-YYYY берем последний день месяца
				year, month, _ := parsed.Date()
				return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC), nil
			case "2006":
				// Для YYYY берем 31 декабря
				year, err := strconv.Atoi(toDate)
				if err != nil {
					continue
				}
				return time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC), nil
			default:
				// DD-MM-YYYY - возвращаем как есть
				return parsed, nil
			}
		}
	}

	return time.Time{}, &time.ParseError{}
}

func (h *Handler) groupTasksByStatus(entries []model.Entry) map[string]interface{} {
	groups := map[string][]model.Entry{
		"open":   {},
		"done":   {},
		"paused": {},
	}

	for _, entry := range entries {
		switch entry.Status {
		case "done":
			groups["done"] = append(groups["done"], entry)
		case "paused":
			groups["paused"] = append(groups["paused"], entry)
		default:
			groups["open"] = append(groups["open"], entry)
		}
	}

	return map[string]interface{}{
		"open": map[string]interface{}{
			"title": "Open Tasks",
			"count": len(groups["open"]),
			"tasks": groups["open"],
		},
		"done": map[string]interface{}{
			"title": "Completed Tasks",
			"count": len(groups["done"]),
			"tasks": groups["done"],
		},
		"paused": map[string]interface{}{
			"title": "Paused Tasks",
			"count": len(groups["paused"]),
			"tasks": groups["paused"],
		},
	}
}
