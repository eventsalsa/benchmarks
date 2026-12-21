package reactors

import (
	"context"
	"fmt"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	eventspb "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/events"
)

// ExpenseApprovedRelay publishes ExpenseApproved events onto the integration topic.
type ExpenseApprovedRelay struct {
	publisher message.Publisher
}

var _ consumer.Reactor = (*ExpenseApprovedRelay)(nil)

// NewExpenseApprovedRelay constructs the outbound relay for ExpenseApproved.
func NewExpenseApprovedRelay(publisher message.Publisher) *ExpenseApprovedRelay {
	return &ExpenseApprovedRelay{publisher: publisher}
}

// Name returns the reactor checkpoint name.
func (r *ExpenseApprovedRelay) Name() string {
	return "expense_approved_relay"
}

// React translates one ExpenseApproved domain event into an ExpenseApprovedV2 protobuf message.
func (r *ExpenseApprovedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := persistence.DecodeEvent(pe)
	if err != nil {
		return fmt.Errorf("decode ExpenseApproved: %w", err)
	}
	var domainEvent eventsv2.ExpenseApproved
	switch ev := decoded.(type) {
	case eventsv2.ExpenseApproved:
		domainEvent = ev
	case eventsv1.ExpenseApproved:
		domainEvent = eventsv2.UpcastFrom(ev)
	default:
		return fmt.Errorf("unexpected ExpenseApproved event type %T", decoded)
	}

	contract := &eventspb.ExpenseApprovedV2{
		ExpenseId:   domainEvent.ExpenseID,
		SubmitterId: domainEvent.SubmitterID,
		ApproverId:  domainEvent.ApproverID,
		AmountCents: domainEvent.AmountCents,
		Currency:    domainEvent.Currency,
		CostCenter:  domainEvent.CostCenter,
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal ExpenseApprovedV2: %w", err)
	}

	msg := message.NewMessageWithContext(ctx, pe.EventID.String(), payload)
	msg.Metadata.Set("event_id", pe.EventID.String())
	if pe.TraceID.Valid {
		msg.Metadata.Set("trace_id", pe.TraceID.String)
	}
	if err := r.publisher.Publish(eventspb.TopicExpenseApprovedV2, msg); err != nil {
		return fmt.Errorf("publish %s: %w", eventspb.TopicExpenseApprovedV2, err)
	}
	return nil
}
