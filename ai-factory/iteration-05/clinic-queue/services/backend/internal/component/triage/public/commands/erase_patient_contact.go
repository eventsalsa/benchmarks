package commands

import (
	"errors"
	"time"
)

var ErrInvalidErasure = errors.New("invalid erasure")

type ErasePatientContact struct {
	TicketID string    `json:"ticket_id"`
	ErasedAt time.Time `json:"erased_at"`
}
