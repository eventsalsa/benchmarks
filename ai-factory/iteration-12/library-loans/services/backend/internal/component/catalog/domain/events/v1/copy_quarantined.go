package events

type CopyQuarantined struct {
	CopyID string `json:"copy_id"`
	Reason string `json:"reason"`
}
