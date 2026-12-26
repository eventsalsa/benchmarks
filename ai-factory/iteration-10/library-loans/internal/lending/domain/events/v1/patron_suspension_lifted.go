package v1

import "time"

type PatronSuspensionLifted struct {
	PatronID string    `json:"patron_id"`
	LiftedAt time.Time `json:"lifted_at"`
}
