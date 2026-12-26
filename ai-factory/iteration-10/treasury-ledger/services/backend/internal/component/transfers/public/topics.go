package public

const (
	// TopicTransferSettledV1 is the legacy cross-context integration contract topic for settled transfers.
	TopicTransferSettledV1 = "transfers.integration.transfer_settled.v1"

	// TopicTransferSettledV2 is the upgraded cross-context integration contract topic carrying
	// external_settlement_ref, settlement_rail, and settlement_batch_id (non-PII).
	TopicTransferSettledV2 = "transfers.integration.transfer_settled.v2"

	// TopicNotifyCustomerOfSettlementV1 is the internal outbox-forwarded command topic
	// written atomically alongside TopicTransferSettledV1 and TopicTransferSettledV2 when a transfer settles.
	TopicNotifyCustomerOfSettlementV1 = "transfers.command.notify_customer_of_settlement.v1"

	// TopicPoison is the durable poison/DLQ topic for unrecoverable broker messages.
	TopicPoison = "eventsalsa.poison"
)
