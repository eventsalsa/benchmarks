package reactors

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	pbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// JournalEntryPostedRelay relays JournalEntryPosted events onto ledger.integration.journal_entry_posted.v1.
type JournalEntryPostedRelay struct {
	pub message.Publisher
}

var _ consumer.Reactor = (*JournalEntryPostedRelay)(nil)

// NewJournalEntryPostedRelay constructs a JournalEntryPostedRelay.
func NewJournalEntryPostedRelay(pub message.Publisher) (*JournalEntryPostedRelay, error) {
	if pub == nil {
		return nil, errors.New("ledger reactors: publisher must not be nil")
	}
	return &JournalEntryPostedRelay{pub: pub}, nil
}

// Name returns the unique consumer handler name.
func (r *JournalEntryPostedRelay) Name() string {
	return "ledger_journal_entry_posted_outbound_relay"
}

// React maps JournalEntryPosted to its Protobuf integration contract and publishes.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *JournalEntryPostedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "JournalEntryPosted" {
		return nil
	}
	ev, err := persistence.FromESEvent(pe)
	if err != nil {
		return fmt.Errorf("decode JournalEntryPosted: %w", err)
	}
	j, ok := ev.(eventsv1.JournalEntryPosted)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}

	srcTransferID := ""
	if j.SourceTransferID != nil {
		srcTransferID = *j.SourceTransferID
	}
	contract := &pbeventsv1.JournalEntryPosted{
		EntryId:          j.EntryID,
		SourceTransferId: srcTransferID,
		Currency:         j.Currency,
		TotalMinor:       j.TotalMinor,
		PostedAt:         timestamps.FromTime(j.PostedAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal JournalEntryPosted contract: %w", err)
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.SetContext(context.WithoutCancel(ctx))
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.TopicJournalEntryPosted,
		BC:          persistence.BoundedContextName,
		ContentType: messaging.ContentTypeProtobuf,
		Encryption:  messaging.EncryptionNone,
		EventID:     pe.EventID.String(),
		TraceID:     pe.TraceID.String,
		CausationID: pe.CausationID.String,
	}
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply messaging envelope: %w", err)
	}
	return r.pub.Publish(public.TopicJournalEntryPosted, msg)
}
