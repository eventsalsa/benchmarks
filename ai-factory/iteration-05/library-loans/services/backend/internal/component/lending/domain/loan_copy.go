package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// Status represents the lifecycle state of a physical library copy.
type Status string

const (
	StatusAvailable         Status = "available"
	StatusCheckedOut        Status = "checked_out"
	StatusPendingInspection Status = "pending_inspection"
	StatusQuarantined       Status = "quarantined"
)

// Event is the marker interface implemented by all lending domain events.
type Event interface {
	EventName() string
}

// LoanCopy is the aggregate state for a single physical copy.
type LoanCopy struct {
	CopyID              string
	ISBN                string
	Title               string
	Status              Status
	ActiveLoanID        string
	BorrowerID          string
	LastReturnedLoanID  string
	LastReturnCondition string
	QuarantineReason    string
	CatalogedBy         string
	UpdatedAt           string
}

// Initial returns the empty aggregate state for copy id.
func Initial(id string) LoanCopy {
	return LoanCopy{CopyID: id}
}

// Evolve folds a single domain event into the aggregate state.
func Evolve(state LoanCopy, event Event) LoanCopy {
	switch ev := event.(type) {
	case eventsv1.CopyCataloged:
		state.ISBN = ev.ISBN
		state.Title = ev.Title
		state.Status = StatusAvailable
		state.ActiveLoanID = ""
		state.BorrowerID = ""
		state.LastReturnedLoanID = ""
		state.LastReturnCondition = ""
		state.QuarantineReason = ""
		state.CatalogedBy = ev.CatalogedBy
		state.UpdatedAt = ev.CatalogedAt
	case eventsv1.LoanCheckedOut:
		state.Status = StatusCheckedOut
		state.ActiveLoanID = ev.LoanID
		state.BorrowerID = ev.PatronID
		state.UpdatedAt = ev.CheckedOutAt
	case eventsv1.LoanReturned:
		state.Status = StatusPendingInspection
		state.ActiveLoanID = ""
		state.BorrowerID = ""
		state.LastReturnedLoanID = ev.LoanID
		state.LastReturnCondition = ev.Condition
		state.UpdatedAt = ev.ReturnedAt
	case eventsv1.CopyRestocked:
		state.Status = StatusAvailable
		state.UpdatedAt = ev.RestockedAt
	case eventsv1.CopyQuarantined:
		state.Status = StatusQuarantined
		state.QuarantineReason = ev.Reason
		state.UpdatedAt = ev.QuarantinedAt
	case eventsv1.DamagedCopyCleared:
		state.Status = StatusAvailable
		state.QuarantineReason = ""
		state.UpdatedAt = ev.ClearedAt
	}
	return state
}

// UpdatedAtTime parses the aggregate's ISO-8601 timestamp for persistence.
func (s LoanCopy) UpdatedAtTime() (time.Time, error) {
	trimmed := strings.TrimSpace(s.UpdatedAt)
	if trimmed == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, trimmed)
}

func parseTimestamp(raw string) (time.Time, error) {
	return time.Parse(time.RFC3339, strings.TrimSpace(raw))
}
