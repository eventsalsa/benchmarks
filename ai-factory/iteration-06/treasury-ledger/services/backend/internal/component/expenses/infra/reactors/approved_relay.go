// Package reactors holds async consumer reactors for expenses.
package reactors

import (
	"context"
	"errors"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/store"
	"uuid"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/persistence"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	publiceventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/events/v2"
)

const (
	relayName         = "ExpenseApprovedRelay"
	metadataEventID   = "event_id"
	metadataTraceID   = "trace_id"
	metadataCausation = "causation_id"
	metadataEventType = "event_type"
	metadataContract  = "contract"
)

// ApprovedRelay publishes committed ExpenseApproved events onto the integration topic.
type ApprovedRelay struct {
	publisher message.Publisher
	topic     string
}

// NewApprovedRelay constructs the outbound relay for ExpenseApproved.
func NewApprovedRelay(publisher message.Publisher, topic string) *ApprovedRelay {
	return &ApprovedRelay{publisher: publisher, topic: topic}
}

// Name returns the consumer handler name used for checkpointing.
func (*ApprovedRelay) Name() string {
	return relayName
}

// React encodes ExpenseApproved as the public v2 Protobuf contract and publishes it.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor value contract
func (r *ApprovedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	ev, err := persistence.FromExpenseApproved(pe)
	if err != nil {
		return err
	}
	contract := &publiceventsv2.ExpenseApproved{
		ExpenseId:   ev.ExpenseID,
		EmployeeId:  ev.EmployeeID,
		ApproverId:  ev.ApproverID,
		AmountCents: ev.AmountCents,
		Currency:    ev.Currency,
		CostCenter:  ev.CostCenter,
		ApprovedAt:  ev.ApprovedAt,
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return err
	}
	if r.publisher == nil {
		return errors.New("expense approved relay publisher is nil")
	}

	msg := message.NewMessage(uuid.New().String(), payload)
	msg.SetContext(ctx)
	msg.Metadata.Set(metadataEventID, pe.EventID.String())
	msg.Metadata.Set(metadataEventType, pe.EventType)
	msg.Metadata.Set(metadataContract, public.ExpenseApprovedV2Contract)
	if pe.TraceID.Valid {
		msg.Metadata.Set(metadataTraceID, pe.TraceID.String)
	}
	if pe.CausationID.Valid {
		msg.Metadata.Set(metadataCausation, pe.CausationID.String)
	}
	return r.publisher.Publish(r.topic, msg)
}
