package subscribers

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"

	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
)

func OnLoanLateFeeIncurred(cb *command.Bus) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
			TraceID:     msg.Metadata.Get(messaging.MetaTraceID),
			CausationID: msg.Metadata.Get(messaging.MetaEventID),
		})
		var c loanspub.LoanLateFeeIncurredContract
		if err := json.Unmarshal(msg.Payload, &c); err != nil {
			return fmt.Errorf("decode LoanLateFeeIncurredContract: %w", err)
		}
		if c.LoanID == "" || c.PatronID == "" || c.AmountCents <= 0 {
			return fmt.Errorf("invalid LoanLateFeeIncurredContract")
		}
		return cb.Dispatch(ctx, finespub.AssessLateFee{
			LoanID:      c.LoanID,
			PatronID:    c.PatronID,
			DaysOverdue: c.DaysOverdue,
			AmountCents: c.AmountCents,
			Currency:    c.Currency,
			AssessedAt:  c.AssessedAt,
		})
	}
}
