package model

import "time"

type Project struct {
	ID        string    `json:"id"`   // slug из имени файла
	Name      string    `json:"name"` // человекочитаемое имя
	UpdatedAt time.Time `json:"updated_at"`
	Size      int64     `json:"size"` // байт
}
