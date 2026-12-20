package v1

// LoanReturned records that an active loan was returned and awaits disposition.
type LoanReturned struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	ReturnedBy string `json:"returned_by"`
	Condition  string `json:"condition"`
	ReturnedAt string `json:"returned_at"`
}

func (LoanReturned) EventName() string { return "LoanReturned" }
