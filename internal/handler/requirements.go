package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"easytracker/internal/storage"
)

func (h *Handler) GetRequirements(w http.ResponseWriter, r *http.Request) {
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

	requirements := storage.ExtractRequirements(content)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(requirements))
}

func (h *Handler) UpdateRequirements(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	// Читаем содержимое тела запроса
	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	var reqContent string
	contentType := r.Header.Get("Content-Type")

	// Проверяем тип содержимого
	if strings.Contains(contentType, "text/plain") {
		// Если содержимое plain text, используем как есть
		reqContent = string(body)
	} else if strings.Contains(contentType, "application/json") {
		// Если JSON, парсим его
		var req struct {
			Content string `json:"content"`
		}

		if err := json.Unmarshal(body, &req); err != nil {
			h.writeError(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		reqContent = req.Content
	} else {
		// По умолчанию считаем plain text
		reqContent = string(body)
	}

	// Читаем текущий проект
	currentContent, err := h.storage.Read(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to read project", http.StatusInternalServerError)
		}
		return
	}

	// Обновляем requirements в содержимом
	newContent := storage.UpdateRequirements(currentContent, reqContent)

	// Сохраняем обновленный контент
	if err := h.storage.Write(id, newContent); err != nil {
		h.writeError(w, "Failed to update project", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
