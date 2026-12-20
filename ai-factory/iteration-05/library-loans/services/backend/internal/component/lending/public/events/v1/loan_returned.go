package v1

const (
	TopicLoanReturnedV1 = "lending.integration.loan_returned.v1"
	TopicDLQV1          = "lending.dlq.v1"
)

// LoanReturnedV1 is the published lending.integration.loan_returned.v1 contract payload.
type LoanReturnedV1 struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	ReturnedBy string `json:"returned_by"`
	Condition  string `json:"condition"`
	ReturnedAt string `json:"returned_at"`
}
