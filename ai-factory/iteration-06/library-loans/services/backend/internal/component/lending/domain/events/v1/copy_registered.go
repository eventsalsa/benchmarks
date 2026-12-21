package events

type CopyRegistered struct {
	CopyID       string `json:"copy_id"`
	Title        string `json:"title"`
	ISBN         string `json:"isbn"`
	RegisteredAt string `json:"registered_at"`
}

func (CopyRegistered) EventName() string { return "CopyRegistered" }
