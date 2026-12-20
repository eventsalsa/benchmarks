package v1

// DamagedCopyCleared records that a quarantined copy was cleared and returned to circulation.
type DamagedCopyCleared struct {
	CopyID    string `json:"copy_id"`
	ClearedBy string `json:"cleared_by"`
	Notes     string `json:"notes"`
	ClearedAt string `json:"cleared_at"`
}

func (DamagedCopyCleared) EventName() string { return "DamagedCopyCleared" }
