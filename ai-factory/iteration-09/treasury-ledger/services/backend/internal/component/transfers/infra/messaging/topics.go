package messaging

const (
	// OutboxForwarderTopic is the transport topic written by the outbox publisher.
	OutboxForwarderTopic = "transfers.outbox"
	// OutboxConsumerGroup is the outbox forwarder's consumer group.
	OutboxConsumerGroup = "transfers.outbox_forwarder"
	// PoisonTopic is the dead-letter topic for exhausted or permanent failures.
	PoisonTopic = "treasury.poison.v1"
	// TopicSettlementNotificationV1 is the internal trigger topic for settled-transfer notifications.
	TopicSettlementNotificationV1 = "transfers.notifications.settlement_requested.v1"
)
