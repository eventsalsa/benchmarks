package reactors

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/watermill/message"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/store"

	expensev1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	expenseevents "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/events"
)

const (
	MetadataEventID = "event_id"
	MetadataTraceID = "trace_id"
)

type ExpenseApprovedRelay struct {
	publisher message.Publisher
}

func NewExpenseApprovedRelay(publisher message.Publisher) *ExpenseApprovedRelay {
	return &ExpenseApprovedRelay{publisher: publisher}
}

func (r *ExpenseApprovedRelay) Name() string {
	return "ExpenseApprovedRelay"
}

func (r *ExpenseApprovedRelay) React(ctx context.Context, event store.PersistedEvent) error {
	var ev expensev1.ExpenseApproved
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return failure.Permanent(err)
	}
	approvedAt := timestamppb.New(ev.ApprovedAt)
	if approvedAt == nil || !approvedAt.IsValid() || ev.ApprovedAt.IsZero() {
		return failure.Permanent(errors.New("expense approved event has invalid approved_at"))
	}
	payload, err := proto.Marshal(&expenseevents.ExpenseApprovedV1{
		ExpenseId:  ev.ExpenseID,
		EmployeeId: ev.EmployeeID,
		ApproverId: ev.ApproverID,
		Currency:   ev.Currency,
		TotalCents: ev.TotalCents,
		ApprovedAt: approvedAt,
	})
	if err != nil {
		return failure.Permanent(err)
	}
	msg := message.NewMessageWithContext(ctx, uuid.NewString(), payload)
	msg.Metadata.Set(MetadataEventID, event.EventID.String())
	if event.TraceID.Valid {
		msg.Metadata.Set(MetadataTraceID, event.TraceID.String)
	} else {
		msg.Metadata.Set(MetadataTraceID, "")
	}
	if err := r.publisher.Publish(expenseevents.TopicExpenseApprovedV1, msg); err != nil {
		return failure.Retryable(err)
	}
	return nil
}

var _ consumer.Reactor = (*ExpenseApprovedRelay)(nil)
