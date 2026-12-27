package v1

import "time"

// AccountFrozen is emitted when an active account is frozen.
type AccountFrozen struct {
	AccountID string    `json:"account_id"`
	Reason    string    `json:"reason"`
	FrozenAt  time.Time `json:"frozen_at"`
}
