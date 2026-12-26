package subscribers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"eventsalsa.dev/consumer/failure"
	evcqrs "eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	evmsg "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type LoanEventHandlers struct {
	bus *command.Bus
}

func NewLoanEventHandlers(bus *command.Bus) *LoanEventHandlers {
	return &LoanEventHandlers{bus: bus}
}

func restoreCausation(msg *message.Message) context.Context {
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	traceID := msg.Metadata.Get(evmsg.MetaTraceID)
	eventID := msg.Metadata.Get(evmsg.MetaEventID)
	if traceID != "" || eventID != "" {
		ctx = evcqrs.WithObservability(ctx, evcqrs.Observability{
			TraceID:     traceID,
			CausationID: eventID,
			CommandID:   "", // ObservabilityMiddleware generates a fresh CommandID.
		})
	}
	return ctx
}

// HandleLoanOpened reacts to LoanOpened by running LoanCheckoutPolicy and
// dispatching MarkCopyBorrowed onto command.Bus.
func (h *LoanEventHandlers) HandleLoanOpened(msg *message.Message) error {
	var ev eventsv1.LoanOpened
	if err := json.Unmarshal(msg.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode LoanOpened: %w", err))
	}
	if strings.TrimSpace(ev.LoanID) == "" || strings.TrimSpace(ev.CopyID) == "" || strings.TrimSpace(ev.PatronID) == "" || ev.BorrowedAt.IsZero() {
		return failure.Permanent(fmt.Errorf("malformed LoanOpened event: missing required fields"))
	}
	ctx := restoreCausation(msg)
	for _, cmd := range domain.LoanCheckoutPolicy(ev) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				log.Printf("policy LoanCheckoutPolicy rejected %T: %v", cmd, err)
				continue
			}
			return err
		}
	}
	return nil
}

// HandleLoanReturned reacts to LoanReturned by running LoanReturnPolicy and
// dispatching all matching commands (RecordAuditEntry always, RestockCopy or
// QuarantineCopy, and AssessLateFee when overdue).
func (h *LoanEventHandlers) HandleLoanReturned(msg *message.Message) error {
	var ev eventsv1.LoanReturned
	if err := json.Unmarshal(msg.Payload, &ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode LoanReturned: %w", err))
	}
	if strings.TrimSpace(ev.LoanID) == "" ||
		strings.TrimSpace(ev.CopyID) == "" ||
		strings.TrimSpace(ev.PatronID) == "" ||
		!domain.IsValidCondition(ev.Condition) ||
		ev.OverdueDays < 0 ||
		ev.ReturnedAt.IsZero() {
		return failure.Permanent(fmt.Errorf("malformed LoanReturned event: missing or invalid required fields"))
	}
	ctx := restoreCausation(msg)
	for _, cmd := range domain.LoanReturnPolicy(ev) {
		if err := h.bus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				log.Printf("policy LoanReturnPolicy rejected %T: %v", cmd, err)
				continue
			}
			return err
		}
	}
	return nil
}
