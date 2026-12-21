package events

const (
	TopicCopyRegistered       = "lending.integration.copy_registered.v1"
	TopicCopyCheckedOut       = "lending.integration.copy_checked_out.v1"
	TopicLoanReturned         = "lending.integration.loan_returned.v1"
	TopicLateFeeAssessed      = "lending.integration.late_fee_assessed.v1"
	TopicCopyReserved         = "lending.integration.copy_reserved.v1"
	TopicReservationCancelled = "lending.integration.reservation_cancelled.v1"
	TopicReservationReady     = "lending.integration.reservation_ready.v1"
	TopicDLQ                  = "lending.dlq"
)
