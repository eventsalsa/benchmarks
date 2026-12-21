package public

// Broker topics and ACL labels owned by payouts.
const (
	DLQTopic                     = "payouts.dlq"
	BankPayoutGatewayOutboundACL = "BankPayoutGateway Outbound ACL"

	ExpenseApprovedV2InboundACL = "ExpenseApproved v2 Inbound ACL"
	// Deprecated: use ExpenseApprovedV2InboundACL.
	ExpenseApprovedInboundACL = "ExpenseApproved Inbound ACL"

	ExpenseApprovedPayoutPolicyName = "ExpenseApprovedPayoutPolicy"
	BankPayoutPolicyName            = "BankPayoutPolicy"
)
