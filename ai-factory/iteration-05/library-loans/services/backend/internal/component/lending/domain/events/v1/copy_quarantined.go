package v1

// CopyQuarantined records that a returned copy was quarantined after inspection.
type CopyQuarantined struct {
	CopyID        string `json:"copy_id"`
	LoanID        string `json:"loan_id"`
	Reason        string `json:"reason"`
	QuarantinedAt string `json:"quarantined_at"`
}

func (CopyQuarantined) EventName() string { return "CopyQuarantined" }
