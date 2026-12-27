package public

// Published cross-context integration event topics owned by transfers.
const (
	TopicTransferSettled          = "transfers.integration.transfer_settled.v1"
	TopicCustomerNotified         = "transfers.integration.customer_notified.v1"
	TopicTransferReversed         = "transfers.integration.transfer_reversed.v1"
	TopicCustomerReversalNotified = "transfers.integration.customer_reversal_notified.v1"
)
