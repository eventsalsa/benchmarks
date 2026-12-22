package messaging

const (
	// TopicPrepareBankSubmission carries PrepareBankSubmission command messages.
	TopicPrepareBankSubmission = "payouts.command.prepare_bank_submission.v1"
	// TopicRecordPayoutAudit carries RecordPayoutAudit command messages.
	TopicRecordPayoutAudit = "payouts.command.record_payout_audit.v1"
	// TopicPoison is the dead-letter topic for exhausted and permanent failures.
	TopicPoison = "eventsalsa.poison"
	// OutboxMessagesTable is the unpartitioned BYTEA outbox table.
	OutboxMessagesTable = "public.outbox_messages"
	// OutboxOffsetsTable is the outbox consumer-group offsets table.
	OutboxOffsetsTable = "public.outbox_offsets"
	// OutboxForwarderTopic is the logical topic carrying enveloped outbox rows.
	OutboxForwarderTopic = "payouts.command.outbox"
	// OutboxConsumerGroup is the forwarder consumer group in public.outbox_offsets.
	OutboxConsumerGroup = "payouts.outbox_forwarder"
	// OutboxForwarderHandlerName is the forwarder handler name inside its router.
	OutboxForwarderHandlerName = "payouts_outbox_forwarder"
)
