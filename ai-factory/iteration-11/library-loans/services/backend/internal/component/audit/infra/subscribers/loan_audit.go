package subscribers

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	auditpub "github.com/example/library-loans/services/backend/internal/component/audit/public"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
)

func eventID(msg *message.Message) string {
	if id := msg.Metadata.Get(messaging.MetaEventID); id != "" {
		return id
	}
	return msg.UUID
}

func withCausation(msg *message.Message) *message.Message {
	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
		CausationID: msg.Metadata.Get(messaging.MetaEventID),
	})
	msg.SetContext(ctx)
	return msg
}

func OnCopyCheckedOut(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c loanspub.CopyCheckedOutContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode CopyCheckedOutContract: %w", err)
		}
		return cb.Dispatch(msg.Context(), auditpub.RecordCheckoutAudit{
			SourceEventID: eventID(msg),
			LoanID:        c.LoanID,
			PatronID:      c.PatronID,
			CopyID:        c.CopyID,
			OccurredAt:    c.CheckedOutAt,
		})
	}
}

func OnCopyReturned(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c loanspub.CopyReturnedContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode CopyReturnedContract: %w", err)
		}
		return cb.Dispatch(msg.Context(), auditpub.RecordReturnAudit{
			SourceEventID: eventID(msg),
			LoanID:        c.LoanID,
			PatronID:      c.PatronID,
			CopyID:        c.CopyID,
			Condition:     c.Condition,
			OccurredAt:    c.ReturnedAt,
		})
	}
}

func OnLoanLateFeeIncurred(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c loanspub.LoanLateFeeIncurredContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode LoanLateFeeIncurredContract: %w", err)
		}
		return cb.Dispatch(msg.Context(), auditpub.RecordLateFeeAudit{
			SourceEventID: eventID(msg),
			LoanID:        c.LoanID,
			PatronID:      c.PatronID,
			CopyID:        c.CopyID,
			DaysOverdue:   c.DaysOverdue,
			AmountCents:   c.AmountCents,
			Currency:      c.Currency,
			OccurredAt:    c.AssessedAt,
		})
	}
}
