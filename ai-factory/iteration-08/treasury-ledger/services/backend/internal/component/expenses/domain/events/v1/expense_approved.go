package v1

// ExpenseApproved records a manager approval of a submitted expense.
type ExpenseApproved struct {
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	ApproverID  string `json:"approver_id"`
	AmountCents int64  `json:"amount_cents"`
	ApprovedAt  string `json:"approved_at"`
}
