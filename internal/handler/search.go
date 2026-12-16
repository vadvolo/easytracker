package handler

import (
	"net/http"
	"strings"
)

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	projectFilter := strings.TrimSpace(r.URL.Query().Get("project"))

	if query == "" {
		h.writeError(w, "Search query is required", http.StatusBadRequest)
		return
	}

	projects, err := h.storage.List()
	if err != nil {
		h.writeError(w, "Failed to list projects", http.StatusInternalServerError)
		return
	}

	var results []map[string]interface{}

	for _, project := range projects {
		// Фильтруем по проекту если указан
		if projectFilter != "" && project.ID != projectFilter {
			continue
		}

		content, err := h.storage.Read(project.ID)
		if err != nil {
			continue // Пропускаем проекты, которые не удается прочитать
		}

		// Простой полнотекстовый поиск
		lines := strings.Split(content, "\n")
		queryLower := strings.ToLower(query)

		for lineNum, line := range lines {
			if strings.Contains(strings.ToLower(line), queryLower) {
				// Добавляем контекст: предыдущую и следующую строку
				context := make([]string, 0, 3)

				if lineNum > 0 {
					context = append(context, lines[lineNum-1])
				}
				context = append(context, line)
				if lineNum < len(lines)-1 {
					context = append(context, lines[lineNum+1])
				}

				results = append(results, map[string]interface{}{
					"project_id":   project.ID,
					"project_name": project.Name,
					"line_number":  lineNum + 1,
					"line":         line,
					"context":      context,
				})
			}
		}
	}

	h.writeJSON(w, map[string]interface{}{
		"query":   query,
		"results": results,
	})
}
