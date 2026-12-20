package v1

// ClearDamagedCopy clears a quarantined copy for circulation.
type ClearDamagedCopy struct {
	CopyID    string `json:"copy_id"`
	ClearedBy string `json:"cleared_by"`
	Notes     string `json:"notes"`
	ClearedAt string `json:"cleared_at"`
}
