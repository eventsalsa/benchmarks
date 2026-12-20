package v1

// CopyRestocked records that a returned copy passed inspection and is available again.
type CopyRestocked struct {
	CopyID      string `json:"copy_id"`
	LoanID      string `json:"loan_id"`
	RestockedAt string `json:"restocked_at"`
}

func (CopyRestocked) EventName() string { return "CopyRestocked" }
