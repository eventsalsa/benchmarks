package eventsv1

// Versioned Watermill topic names owned by the lending bounded context.
const (
	TopicLoanReturnedV1              = "lending.integration.loan_returned.v1"
	TopicLateReturnRecordedV1        = "lending.integration.late_return_recorded.v1"
	TopicReservationClaimRequestedV1 = "lending.integration.reservation_claim_requested.v1"
	TopicLateFeeAssessedV1           = "lending.internal.late_fee_assessed.v1"
	TopicDLQ                         = "lending.dlq"
)
