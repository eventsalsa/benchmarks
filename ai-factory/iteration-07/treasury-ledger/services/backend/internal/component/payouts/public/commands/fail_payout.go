package commands

// FailPayout is the public command contract to mark a payout failed.
type FailPayout struct {
	PayoutID string `json:"payout_id"`
	Reason   string `json:"reason"`
}
