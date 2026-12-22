package reactors

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	"treasury-ledger/backend/internal/component/expenses/domain"
	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
	"treasury-ledger/backend/internal/component/expenses/infra/persistence"
	publiccontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	contractv2 "treasury-ledger/backend/internal/component/expenses/public/events/v2"
)

// ExpenseApprovedRelay publishes ExpenseApproved as the immutable v2 integration contract.
type ExpenseApprovedRelay struct {
	publisher message.Publisher
	policy    domain.ExpenseApprovedPolicy
}

var _ consumer.Reactor = (*ExpenseApprovedRelay)(nil)

// NewExpenseApprovedRelay constructs the outbound ACL relay.
func NewExpenseApprovedRelay(publisher message.Publisher) *ExpenseApprovedRelay {
	return &ExpenseApprovedRelay{publisher: publisher}
}

// Name returns the unique consumer handler name.
func (r *ExpenseApprovedRelay) Name() string {
	return "expense_approved_relay"
}

// React translates ExpenseApproved into expenses.integration.expense_approved.v2 and publishes it.
func (r *ExpenseApprovedRelay) React(ctx context.Context, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[any](event)
	if err != nil {
		return failure.Permanent(err)
	}

	approved, err := upcastExpenseApproved(decoded)
	if err != nil {
		return failure.Permanent(err)
	}

	outbound := r.policy.OnExpenseApproved(approved)
	payload, err := proto.Marshal(&contractv2.ExpenseApprovedV2{
		ExpenseId:   outbound.ExpenseID,
		SubmitterId: outbound.SubmitterID,
		ApproverId:  outbound.ApproverID,
		AmountCents: outbound.AmountCents,
		Currency:    outbound.Currency,
		CostCenter:  outbound.CostCenter,
		ApprovedAt:  outbound.ApprovedAt,
	})
	if err != nil {
		return failure.Permanent(err)
	}

	eventID := event.EventID.String()
	traceID := ""
	if event.TraceID.Valid {
		traceID = event.TraceID.String
	}
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	envelope := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        publiccontracts.TopicExpenseApprovedV2,
		BC:          "expenses",
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := envelope.ApplyToMap(msg.Metadata); err != nil {
		return failure.Permanent(err)
	}
	return r.publisher.Publish(publiccontracts.TopicExpenseApprovedV2, msg)
}

func upcastExpenseApproved(decoded any) (eventsv2.ExpenseApproved, error) {
	switch ev := decoded.(type) {
	case eventsv1.ExpenseApproved:
		return (eventsv2.ExpenseApproved{}).UpcastFrom(ev)
	case eventsv2.ExpenseApproved:
		return ev.WithDefaults(), nil
	default:
		return eventsv2.ExpenseApproved{}, fmt.Errorf("unexpected approved event type %T", decoded)
	}
}
