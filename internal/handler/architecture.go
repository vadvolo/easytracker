package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"easytracker/internal/storage"
)

func (h *Handler) GetArchitecture(w http.ResponseWriter, r *http.Request) {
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

	architecture := storage.ExtractArchitecture(content)

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(architecture))
}

func (h *Handler) UpdateArchitecture(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}

	var archContent string
	contentType := r.Header.Get("Content-Type")
	if strings.Contains(contentType, "application/json") {
		var req struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			h.writeError(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		archContent = req.Content
	} else {
		archContent = string(body)
	}

	currentContent, err := h.storage.Read(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to read project", http.StatusInternalServerError)
		}
		return
	}

	newContent := storage.UpdateArchitecture(currentContent, archContent)

	if err := h.storage.Write(id, newContent); err != nil {
		h.writeError(w, "Failed to update project", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
