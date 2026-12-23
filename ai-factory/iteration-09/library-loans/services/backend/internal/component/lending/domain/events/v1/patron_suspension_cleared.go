package v1

import "time"

// PatronSuspensionCleared records that a patron suspension hold was cleared.
type PatronSuspensionCleared struct {
	PatronID  string    `json:"patron_id"`
	ClearedAt time.Time `json:"cleared_at"`
}

func (PatronSuspensionCleared) isEvent() {}
