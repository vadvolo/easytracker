package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"easytracker/internal/storage"
)

var errConflict = errors.New("revision conflict")

func revision(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func (h *Handler) GetInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]interface{}{
		"mode":    h.config.Mode(),
		"version": h.config.Version,
	}

	if h.config.IsLocal {
		info["local_dir"] = h.config.LocalDir
		info["extensions"] = h.config.Extensions
	}

	h.writeJSON(w, info)
}

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.storage.List()
	if err != nil {
		h.writeError(w, "Failed to list projects", http.StatusInternalServerError)
		return
	}

	h.writeJSON(w, projects)
}

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		h.writeError(w, "Project name is required", http.StatusBadRequest)
		return
	}

	// Создаем ID из имени
	id := storage.Slugify(req.Name)

	// Проверяем, существует ли уже проект с таким ID
	if _, err := h.storage.Read(id); err == nil {
		h.writeError(w, "Project with this name already exists", http.StatusConflict)
		return
	}

	// Создаем новый проект с базовым содержимым
	initialContent := "# " + req.Name + "\n\n## " + storage.GetTodayDate() + "\n\n- [ ] Первая задача\n"

	if err := h.storage.Write(id, initialContent); err != nil {
		h.writeError(w, "Failed to create project", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	h.writeJSON(w, map[string]string{"id": id})
}

func (h *Handler) GetProject(w http.ResponseWriter, r *http.Request) {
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

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Revision", revision(content))
	w.Write([]byte(content))
}

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	var req struct {
		Content string `json:"content"`
		// Revision — X-Revision версии, которую правил клиент. Если файл с тех
		// пор изменился (например, его дополнил бот), запись отклоняется.
		Revision string `json:"revision"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	var err error
	if req.Revision == "" {
		err = h.storage.Write(id, req.Content)
	} else {
		err = h.storage.Update(id, func(content string) (string, error) {
			if revision(content) != req.Revision {
				return "", errConflict
			}
			return req.Content, nil
		})
	}
	if errors.Is(err, errConflict) {
		h.writeError(w, "Project was changed since it was loaded", http.StatusConflict)
		return
	}
	if err != nil {
		h.writeError(w, "Failed to update project", http.StatusInternalServerError)
		return
	}

	w.Header().Set("X-Revision", revision(req.Content))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	id := h.getProjectID(r)
	if id == "" {
		h.writeError(w, "Project ID is required", http.StatusBadRequest)
		return
	}

	if err := h.storage.Delete(id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			h.writeError(w, "Project not found", http.StatusNotFound)
		} else {
			h.writeError(w, "Failed to delete project", http.StatusInternalServerError)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
