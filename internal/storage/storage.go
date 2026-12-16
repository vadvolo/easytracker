package storage

import "easytracker/internal/model"

type Storage interface {
	List() ([]model.Project, error)
	Read(id string) (string, error)
	Write(id, content string) error
	Delete(id string) error
	// Watch возвращает канал событий об изменениях файлов извне.
	// В server mode — возвращает nil (watcher не нужен).
	Watch() <-chan WatchEvent
}

type WatchEvent struct {
	ProjectID string // какой файл изменился
	Op        string // "write" | "delete" | "create"
}
