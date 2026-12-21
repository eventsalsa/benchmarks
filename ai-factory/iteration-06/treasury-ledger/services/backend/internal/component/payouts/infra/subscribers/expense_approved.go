// Package subscribers contains Watermill inbound ACL handlers for payouts.
package subscribers

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	publicv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/events/v2"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

const (
	metadataEventID = "event_id"
	metadataTraceID = "trace_id"
)

// ExpenseApprovedSubscriber is the inbound ACL translating the expenses contract into QueuePayout.
type ExpenseApprovedSubscriber struct {
	bus    *command.Bus
	policy domain.ExpenseApprovedPayoutPolicy
	clock  func() time.Time
}

// NewExpenseApprovedSubscriber constructs the inbound ACL subscriber.
func NewExpenseApprovedSubscriber(bus *command.Bus) *ExpenseApprovedSubscriber {
	return &ExpenseApprovedSubscriber{
		bus:    bus,
		policy: domain.ExpenseApprovedPayoutPolicy{},
		clock:  time.Now,
	}
}

// HandleMessage decodes the public contract and dispatches QueuePayout with restored causation.
func (s *ExpenseApprovedSubscriber) HandleMessage(msg *message.Message) error {
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	var contract publicv2.ExpenseApproved
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		return failure.Permanent(fmt.Errorf("expenses.expense_approved.v2 decode failed: %w", err))
	}

	eventID := msg.Metadata.Get(metadataEventID)
	traceID := msg.Metadata.Get(metadataTraceID)
	if eventID != "" || traceID != "" {
		ctx = cqrs.WithObservability(ctx, cqrs.Observability{
			TraceID:     traceID,
			CausationID: eventID,
		})
	}

	queuedAt := s.clock().UTC().Format(time.RFC3339)
	queued := s.policy.Decide(domain.ExpenseApprovedContract{
		ExpenseID:   contract.GetExpenseId(),
		EmployeeID:  contract.GetEmployeeId(),
		ApproverID:  contract.GetApproverId(),
		AmountCents: contract.GetAmountCents(),
		Currency:    contract.GetCurrency(),
		CostCenter:  contract.GetCostCenter(),
		ApprovedAt:  contract.GetApprovedAt(),
	}, queuedAt)

	cmd := &commands.QueuePayout{
		PayoutId:    queued.PayoutID,
		ExpenseId:   queued.ExpenseID,
		EmployeeId:  queued.EmployeeID,
		AmountCents: queued.AmountCents,
		Currency:    queued.Currency,
		CostCenter:  queued.CostCenter,
	}
	if err := s.bus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
	return nil
}
