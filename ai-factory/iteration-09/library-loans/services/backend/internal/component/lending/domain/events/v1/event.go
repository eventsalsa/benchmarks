package v1

// Event is implemented by every versioned lending domain event.
type Event interface {
	isEvent()
}

// Name returns the canonical event name used by the choreography spec and outbox.
func Name(ev Event) string {
	switch ev.(type) {
	case PatronRegistered:
		return "PatronRegistered"
	case PatronContactUpdated:
		return "PatronContactUpdated"
	case PatronContactErased:
		return "PatronContactErased"
	case PatronSuspended:
		return "PatronSuspended"
	case PatronSuspensionCleared:
		return "PatronSuspensionCleared"
	case CopyAdded:
		return "CopyAdded"
	case CopyMarkedOnLoan:
		return "CopyMarkedOnLoan"
	case CopyRestocked:
		return "CopyRestocked"
	case CopyQuarantined:
		return "CopyQuarantined"
	case LoanCheckedOut:
		return "LoanCheckedOut"
	case LoanReturned:
		return "LoanReturned"
	case LateFeeAssessed:
		return "LateFeeAssessed"
	case ReturnAuditRecorded:
		return "ReturnAuditRecorded"
	default:
		return ""
	}
}
