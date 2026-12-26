package events

import "time"

const (
	TopicLoanOpenedV1         = "lending.events.loan_opened.v1"
	TopicLoanReturnedV1       = "lending.events.loan_returned.v1"
	TopicLateFeeAssessedV1    = "lending.events.late_fee_assessed.v1"
	TopicContractLoanReturned = "lending.integration.loan_returned.v1"
	TopicPoison               = "lending.poison"

	BoundedContext = "lending"
)

type LoanReturnedV1 struct {
	LoanID      string    `json:"loan_id"`
	CopyID      string    `json:"copy_id"`
	PatronID    string    `json:"patron_id"`
	DueAt       time.Time `json:"due_at"`
	ReturnedAt  time.Time `json:"returned_at"`
	Condition   string    `json:"condition"`
	OverdueDays int64     `json:"overdue_days"`
}
