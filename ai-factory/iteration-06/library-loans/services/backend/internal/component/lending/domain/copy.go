package domain

import (
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type CopyStatus string

const (
	CopyStatusUnknown    CopyStatus = ""
	CopyStatusAvailable  CopyStatus = "available"
	CopyStatusCheckedOut CopyStatus = "checked_out"
)

type Event interface {
	EventName() string
}

type LoanRecord struct {
	LoanID       string
	PatronID     string
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   time.Time
}

func (l LoanRecord) IsReturned() bool {
	return !l.ReturnedAt.IsZero()
}

type Copy struct {
	CopyID       string
	Title        string
	ISBN         string
	Status       CopyStatus
	ActiveLoanID string
	Loans        map[string]LoanRecord
	Version      int64
}

type Decider struct{}

func (Decider) Initial(id string) Copy {
	return Copy{CopyID: id}
}

func (Decider) Evolve(state Copy, event Event) Copy {
	switch e := event.(type) {
	case eventsv1.CopyRegistered:
		return Copy{
			CopyID:  e.CopyID,
			Title:   e.Title,
			ISBN:    e.ISBN,
			Status:  CopyStatusAvailable,
			Loans:   state.Loans,
			Version: state.Version,
		}
	case eventsv1.CopyCheckedOut:
		loans := cloneLoans(state.Loans)
		loans[e.LoanID] = LoanRecord{
			LoanID:       e.LoanID,
			PatronID:     e.PatronID,
			CheckedOutAt: parseEventTime(e.CheckedOutAt),
			DueAt:        parseEventTime(e.DueAt),
		}
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       CopyStatusCheckedOut,
			ActiveLoanID: e.LoanID,
			Loans:        loans,
			Version:      state.Version,
		}
	case eventsv1.LoanReturned:
		loans := cloneLoans(state.Loans)
		record := loans[e.LoanID]
		record.ReturnedAt = parseEventTime(e.ReturnedAt)
		loans[e.LoanID] = record
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       CopyStatusAvailable,
			ActiveLoanID: "",
			Loans:        loans,
			Version:      state.Version,
		}
	case eventsv1.LateFeeAssessed:
		return state
	default:
		return state
	}
}

func cloneLoans(source map[string]LoanRecord) map[string]LoanRecord {
	cloned := make(map[string]LoanRecord, len(source)+1)
	for id, record := range source {
		cloned[id] = record
	}
	return cloned
}

func formatEventTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseEventTime(raw string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, _ = time.Parse(time.RFC3339, raw)
	}
	return parsed
}
