package subscribers

import (
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"

	expenseeventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/events/v2"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
)

const (
	metadataEventID = "event_id"
	metadataTraceID = "trace_id"
)

type ExpenseApprovedSubscriber struct {
	bus *command.Bus
}

func NewExpenseApprovedSubscriber(bus *command.Bus) *ExpenseApprovedSubscriber {
	return &ExpenseApprovedSubscriber{bus: bus}
}

func (s *ExpenseApprovedSubscriber) Handle(msg *message.Message) error {
	ev := &expenseeventsv2.ExpenseApprovedV2{}
	if err := proto.Unmarshal(msg.Payload, ev); err != nil {
		return failure.Permanent(fmt.Errorf("decode expense approved contract: %w", err))
	}
	approvedAt := ev.GetApprovedAt()
	if approvedAt == nil || !approvedAt.IsValid() {
		return failure.Permanent(errors.New("expense approved contract missing valid approved_at"))
	}
	ctx := msg.Context()
	ctx = cqrs.WithObservability(ctx, cqrs.Observability{
		TraceID:     msg.Metadata.Get(metadataTraceID),
		CausationID: msg.Metadata.Get(metadataEventID),
	})
	cmd := domain.ExpenseApprovedPolicy(domain.ApprovedExpenseNotice{
		ExpenseID:  ev.GetExpenseId(),
		EmployeeID: ev.GetEmployeeId(),
		ApproverID: ev.GetApproverId(),
		Currency:   ev.GetCurrency(),
		TotalCents: ev.GetTotalCents(),
		CostCenter: ev.GetCostCenter(),
		ApprovedAt: approvedAt.AsTime(),
	})
	return s.bus.Dispatch(ctx, cmd)
}
