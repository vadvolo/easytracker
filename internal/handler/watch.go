package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func (h *Handler) Watch(w http.ResponseWriter, r *http.Request) {
	// Проверяем, что мы в local mode
	if !h.config.IsLocal {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Настраиваем SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// Получаем канал событий от storage
	events := h.storage.Watch()
	if events == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Создаем ticker для keep-alive
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Отправляем начальное сообщение
	fmt.Fprintf(w, "event: connected\ndata: {}\n\n")
	flusher.Flush()

	for {
		select {
		case event, ok := <-events:
			if !ok {
				return // Канал закрыт
			}

			// Сериализуем событие в JSON
			data, err := json.Marshal(event)
			if err != nil {
				continue
			}

			// Отправляем SSE событие
			fmt.Fprintf(w, "event: file-changed\ndata: %s\n\n", data)
			flusher.Flush()

		case <-ticker.C:
			// Отправляем keep-alive
			fmt.Fprintf(w, "event: ping\ndata: {}\n\n")
			flusher.Flush()

		case <-r.Context().Done():
			return // Клиент отключился
		}
	}
}
