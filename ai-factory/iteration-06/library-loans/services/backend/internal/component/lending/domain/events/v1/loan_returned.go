package events

type LoanReturned struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	PatronID   string `json:"patron_id"`
	ReturnedAt string `json:"returned_at"`
	Overdue    bool   `json:"overdue"`
}

func (LoanReturned) EventName() string { return "LoanReturned" }
