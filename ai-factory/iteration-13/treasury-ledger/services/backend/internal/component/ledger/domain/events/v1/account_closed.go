package v1

import "time"

// AccountClosed is emitted when a zero-balance account is closed.
type AccountClosed struct {
	AccountID string    `json:"account_id"`
	ClosedAt  time.Time `json:"closed_at"`
}
