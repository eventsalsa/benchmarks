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
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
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

func OnPatronStatus(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c patronspub.PatronStatusContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode PatronStatusContract: %w", err)
		}
		if c.PatronID == "" || c.Status == "" {
			return fmt.Errorf("invalid PatronStatusContract: missing patron_id or status")
		}
		return cb.Dispatch(msg.Context(), loanspub.SyncPatronStatus{
			PatronID: c.PatronID,
			Status:   c.Status,
			SyncedAt: c.OccurredAt,
		})
	}
}

func OnCopyStatus(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		msg = withCausation(msg)
		var c catalogpub.CopyStatusContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode CopyStatusContract: %w", err)
		}
		if c.CopyID == "" || c.Status == "" {
			return fmt.Errorf("invalid CopyStatusContract: missing copy_id or status")
		}
		return cb.Dispatch(msg.Context(), loanspub.SyncCopyStatus{
			CopyID:   c.CopyID,
			Status:   c.Status,
			SyncedAt: c.OccurredAt,
		})
	}
}
