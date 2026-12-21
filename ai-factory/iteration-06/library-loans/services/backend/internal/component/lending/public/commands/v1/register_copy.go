package commands

import "time"

type RegisterCopy struct {
	CopyID       string    `json:"copy_id"`
	Title        string    `json:"title"`
	ISBN         string    `json:"isbn"`
	RegisteredAt time.Time `json:"registered_at"`
}
