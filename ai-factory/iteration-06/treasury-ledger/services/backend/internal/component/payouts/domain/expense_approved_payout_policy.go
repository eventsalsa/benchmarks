package domain

// ExpenseApprovedContract is the inbound ACL notice derived from the
// expenses.integration.expense_approved.v1 contract.
type ExpenseApprovedContract struct {
	ExpenseID   string
	EmployeeID  string
	ApproverID  string
	AmountCents int64
	Currency    string
	ApprovedAt  string
}

// ExpenseApprovedPayoutPolicy deterministically maps approved expenses onto payouts.
type ExpenseApprovedPayoutPolicy struct{}

// Name returns the policy name declared in the choreography specification.
func (ExpenseApprovedPayoutPolicy) Name() string {
	return "ExpenseApprovedPayoutPolicy"
}

// Decide translates an approved-expense contract into a deterministic QueuePayout command.
func (ExpenseApprovedPayoutPolicy) Decide(contract ExpenseApprovedContract, queuedAt string) QueuePayout {
	return QueuePayout{
		PayoutID:    "payout-" + contract.ExpenseID,
		ExpenseID:   contract.ExpenseID,
		EmployeeID:  contract.EmployeeID,
		AmountCents: contract.AmountCents,
		Currency:    contract.Currency,
		QueuedAt:    queuedAt,
	}
}
