package v1

import "time"

type CopyRegistered struct {
	CopyID       string    `json:"copy_id"`
	ISBN         string    `json:"isbn"`
	Title        string    `json:"title"`
	Author       string    `json:"author"`
	RegisteredAt time.Time `json:"registered_at"`
}
