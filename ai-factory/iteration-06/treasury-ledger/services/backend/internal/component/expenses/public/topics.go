package public

// Versioned cross-context integration contract identifiers for expenses.
const (
	// Deprecated: use ExpenseApprovedV2Topic.
	ExpenseApprovedV1Topic = "expenses.integration.expense_approved.v1"
	// Deprecated: use ExpenseApprovedV2Contract.
	ExpenseApprovedV1Contract = "expenses.integration.expense_approved.v1"
	// Deprecated: use ExpenseApprovedV2DisplayName.
	ExpenseApprovedV1DisplayName = "Expense Approved v1"

	ExpenseApprovedV2Topic       = "expenses.integration.expense_approved.v2"
	ExpenseApprovedV2Contract    = "expenses.integration.expense_approved.v2"
	ExpenseApprovedV2DisplayName = "Expense Approved v2"
	ExpenseApprovedV2OutboundACL = "ExpenseApproved v2 Outbound ACL"

	// Deprecated: use ExpenseApprovedV2OutboundACL.
	ExpenseApprovedOutboundACL = "ExpenseApproved Outbound ACL"
)
