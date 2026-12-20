package v1

// ReturnCopy returns an active loan as a patron.
type ReturnCopy struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	ReturnedBy string `json:"returned_by"`
	Condition  string `json:"condition"`
	ReturnedAt string `json:"returned_at"`
}
