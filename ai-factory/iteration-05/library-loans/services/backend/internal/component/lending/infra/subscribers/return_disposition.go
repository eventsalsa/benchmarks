package subscribers

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/messaging"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

// ReturnDisposition consumes LoanReturned contracts and dispatches disposition commands.
type ReturnDisposition struct {
	commands *command.Bus
}

// NewReturnDisposition constructs the LoanReturned inbound subscriber.
func NewReturnDisposition(commands *command.Bus) *ReturnDisposition {
	return &ReturnDisposition{commands: commands}
}

// Handle decodes lending.integration.loan_returned.v1, evaluates the policy, and dispatches.
func (s *ReturnDisposition) Handle(msg *message.Message) error {
	var payload publiceventsv1.LoanReturnedV1
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		return fmt.Errorf("%w: decode loan_returned contract: %v", messaging.ErrPermanent, err)
	}
	copyID := strings.TrimSpace(payload.CopyID)
	loanID := strings.TrimSpace(payload.LoanID)
	returnedBy := strings.TrimSpace(payload.ReturnedBy)
	condition := strings.TrimSpace(payload.Condition)
	returnedAt := strings.TrimSpace(payload.ReturnedAt)
	if copyID == "" || loanID == "" || returnedBy == "" || condition == "" || returnedAt == "" {
		return fmt.Errorf("%w: loan_returned contract missing required field", messaging.ErrPermanent)
	}
	if _, err := time.Parse(time.RFC3339, returnedAt); err != nil {
		return fmt.Errorf("%w: loan_returned contract invalid returned_at: %v", messaging.ErrPermanent, err)
	}

	action, err := domain.EvaluateReturnDisposition(eventsv1.LoanReturned{
		CopyID:     copyID,
		LoanID:     loanID,
		ReturnedBy: returnedBy,
		Condition:  condition,
		ReturnedAt: returnedAt,
	})
	if err != nil {
		return fmt.Errorf("%w: evaluate return disposition: %w", messaging.ErrPermanent, err)
	}

	ctx := cqrs.WithObservability(msg.Context(), cqrs.Observability{
		CommandID:   "",
		TraceID:     msg.Metadata.Get(messaging.MetadataTraceID),
		CausationID: msg.Metadata.Get(messaging.MetadataEventID),
	})
	switch cmd := action.(type) {
	case domain.RestockCopy:
		return s.commands.Dispatch(ctx, cmd)
	case domain.QuarantineDamagedCopy:
		return s.commands.Dispatch(ctx, cmd)
	default:
		return fmt.Errorf("%w: unsupported disposition %T", messaging.ErrPermanent, action)
	}
}
