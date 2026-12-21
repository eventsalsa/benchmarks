package public

// Broker topics and ACL labels owned by payouts.
const (
	DLQTopic                        = "payouts.dlq"
	ExpenseApprovedInboundACL       = "ExpenseApproved Inbound ACL"
	BankPayoutGatewayOutboundACL    = "BankPayoutGateway Outbound ACL"
	ExpenseApprovedPayoutPolicyName = "ExpenseApprovedPayoutPolicy"
	BankPayoutPolicyName            = "BankPayoutPolicy"
)
