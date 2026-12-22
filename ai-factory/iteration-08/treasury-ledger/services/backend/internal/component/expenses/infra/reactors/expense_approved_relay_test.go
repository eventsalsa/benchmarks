package reactors_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
	"treasury-ledger/backend/internal/component/expenses/infra/reactors"
	publiccontracts "treasury-ledger/backend/internal/component/expenses/public/events"
	contractv2 "treasury-ledger/backend/internal/component/expenses/public/events/v2"
)

type capturePublisher struct {
	msgs   map[string][]*message.Message
	topics []string
}

func (p *capturePublisher) Publish(topic string, msgs ...*message.Message) error {
	p.topics = append(p.topics, topic)
	if p.msgs == nil {
		p.msgs = make(map[string][]*message.Message)
	}
	p.msgs[topic] = append(p.msgs[topic], msgs...)
	return nil
}

func (p *capturePublisher) Close() error {
	return nil
}

func persistedApprovedEvent(t *testing.T, event any, eventVersion int, eventID uuid.UUID) store.PersistedEvent {
	t.Helper()
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	return store.PersistedEvent{
		EventType:      "ExpenseApproved",
		EventVersion:   eventVersion,
		StreamType:     "Expense",
		StreamID:       "exp-1",
		StreamVersion:  2,
		GlobalPosition: 10,
		EventID:        eventID,
		Payload:        payload,
		TraceID:        store.NullString{String: "trace-expense-1", Valid: true},
		CreatedAt:      time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
}

func TestExpenseApprovedRelayPublishesImmutableV2Contract(t *testing.T) {
	t.Parallel()

	eventID := uuid.New()
	domainEvent := eventsv2.ExpenseApproved{
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 5000,
		Currency:    "EUR",
		CostCenter:  "ENG",
		ApprovedAt:  "2026-01-02T00:00:00Z",
	}
	publisher := &capturePublisher{}
	relay := reactors.NewExpenseApprovedRelay(publisher)

	if err := relay.React(context.Background(), persistedApprovedEvent(t, domainEvent, 2, eventID)); err != nil {
		t.Fatalf("React: %v", err)
	}
	assertPublishedV2Contract(t, publisher, eventID, domainEvent)
}

func TestExpenseApprovedRelayUpcastsHistoricalV1ToV2Contract(t *testing.T) {
	t.Parallel()

	eventID := uuid.New()
	historical := eventsv1.ExpenseApproved{
		ExpenseID:   "exp-1",
		SubmitterID: "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 5000,
		ApprovedAt:  "2026-01-02T00:00:00Z",
	}
	publisher := &capturePublisher{}
	relay := reactors.NewExpenseApprovedRelay(publisher)

	if err := relay.React(context.Background(), persistedApprovedEvent(t, historical, 1, eventID)); err != nil {
		t.Fatalf("React: %v", err)
	}
	assertPublishedV2Contract(t, publisher, eventID, eventsv2.ExpenseApproved{
		ExpenseID:   historical.ExpenseID,
		SubmitterID: historical.SubmitterID,
		ApproverID:  historical.ApproverID,
		AmountCents: historical.AmountCents,
		Currency:    eventsv2.DefaultCurrency,
		CostCenter:  eventsv2.DefaultCostCenter,
		ApprovedAt:  historical.ApprovedAt,
	})
}

func assertPublishedV2Contract(
	t *testing.T,
	publisher *capturePublisher,
	eventID uuid.UUID,
	domainEvent eventsv2.ExpenseApproved,
) {
	t.Helper()

	if len(publisher.topics) != 1 || publisher.topics[0] != publiccontracts.TopicExpenseApprovedV2 {
		t.Fatalf("published topics = %#v, want [%s]", publisher.topics, publiccontracts.TopicExpenseApprovedV2)
	}

	published := publisher.msgs[publiccontracts.TopicExpenseApprovedV2]
	if len(published) != 1 {
		t.Fatalf("published messages = %d, want 1", len(published))
	}
	msg := published[0]
	if msg.UUID != eventID.String() {
		t.Fatalf("message UUID = %s, want %s", msg.UUID, eventID.String())
	}

	wantMetadata := map[string]string{
		messaging.MetaKind:        "event",
		messaging.MetaScope:       "contract",
		messaging.MetaType:        publiccontracts.TopicExpenseApprovedV2,
		messaging.MetaBC:          "expenses",
		messaging.MetaContentType: "application/protobuf",
		messaging.MetaTraceID:     "trace-expense-1",
		messaging.MetaCausationID: eventID.String(),
		messaging.MetaEventID:     eventID.String(),
		messaging.MetaEncryption:  "none",
	}
	for key, want := range wantMetadata {
		if got := msg.Metadata.Get(key); got != want {
			t.Errorf("metadata %s = %q, want %q", key, got, want)
		}
	}

	var contract contractv2.ExpenseApprovedV2
	if err := proto.Unmarshal(msg.Payload, &contract); err != nil {
		t.Fatalf("unmarshal contract: %v", err)
	}
	if contract.GetExpenseId() != domainEvent.ExpenseID ||
		contract.GetSubmitterId() != domainEvent.SubmitterID ||
		contract.GetApproverId() != domainEvent.ApproverID ||
		contract.GetAmountCents() != domainEvent.AmountCents ||
		contract.GetCurrency() != domainEvent.Currency ||
		contract.GetCostCenter() != domainEvent.CostCenter ||
		contract.GetApprovedAt() != domainEvent.ApprovedAt {
		t.Fatalf("unexpected contract payload: %+v", &contract)
	}
}
