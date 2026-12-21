package v1

// CopyRegistered records that a physical library copy was registered.
type CopyRegistered struct {
	CopyID       string `json:"copy_id"`
	ISBN         string `json:"isbn"`
	Title        string `json:"title"`
	RegisteredAt string `json:"registered_at"`
}

// EventName returns the canonical event name.
func (CopyRegistered) EventName() string { return "CopyRegistered" }
