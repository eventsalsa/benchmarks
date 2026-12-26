package subscribers

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
)

func withCausation(msg *message.Message) *message.Message {
	ctx := msg.Context()
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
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
		if c.CopyID == "" || c.LoanID == "" {
			return fmt.Errorf("invalid CopyCheckedOutContract: missing copy_id or loan_id")
		}
		return cb.Dispatch(msg.Context(), catalogpub.MarkCopyCheckedOut{
			CopyID: c.CopyID,
			LoanID: c.LoanID,
		})
	}
}

func OnCopyReturnedIntact(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c loanspub.CopyReturnedContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode CopyReturnedContract: %w", err)
		}
		if c.CopyID == "" || c.LoanID == "" {
			return fmt.Errorf("invalid CopyReturnedContract: missing copy_id or loan_id")
		}
		return cb.Dispatch(msg.Context(), catalogpub.RestockCopy{
			CopyID: c.CopyID,
			LoanID: c.LoanID,
		})
	}
}

func OnCopyReturnedDamaged(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c loanspub.CopyReturnedContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode CopyReturnedContract: %w", err)
		}
		if c.CopyID == "" || c.LoanID == "" {
			return fmt.Errorf("invalid CopyReturnedContract: missing copy_id or loan_id")
		}
		return cb.Dispatch(msg.Context(), catalogpub.QuarantineCopy{
			CopyID: c.CopyID,
			LoanID: c.LoanID,
			Reason: "returned_damaged",
		})
	}
}
