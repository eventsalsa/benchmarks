package v1

// DeskReturnCopy returns an active loan on behalf of a patron at the library desk.
type DeskReturnCopy struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	ReturnedBy string `json:"returned_by"`
	Condition  string `json:"condition"`
	ReturnedAt string `json:"returned_at"`
}
