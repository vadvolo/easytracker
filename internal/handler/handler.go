package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"easytracker/internal/config"
	"easytracker/internal/storage"
)

type Handler struct {
	storage storage.Storage
	config  *config.Config
}

func New(storage storage.Storage, config *config.Config) *Handler {
	return &Handler{
		storage: storage,
		config:  config,
	}
}

func (h *Handler) writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, "Failed to encode JSON", http.StatusInternalServerError)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func (h *Handler) getProjectID(r *http.Request) string {
	path := r.URL.Path

	if strings.HasPrefix(path, "/api/projects/") {
		id := path[len("/api/projects/"):]
		// Remove any trailing path parts
		if idx := strings.Index(id, "/"); idx != -1 {
			id = id[:idx]
		}
		return id
	}

	return ""
}
