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

	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	pbeventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// JournalEntryPostedV2Relay relays all JournalEntryPosted events onto ledger.integration.journal_entry_posted.v2.
type JournalEntryPostedV2Relay struct {
	pub     message.Publisher
	decoder *persistence.Decoder
}

var _ consumer.Reactor = (*JournalEntryPostedV2Relay)(nil)

// NewJournalEntryPostedV2Relay constructs a JournalEntryPostedV2Relay.
func NewJournalEntryPostedV2Relay(pub message.Publisher) (*JournalEntryPostedV2Relay, error) {
	if pub == nil {
		return nil, errors.New("ledger reactors: publisher must not be nil")
	}
	dec, err := persistence.NewEventDecoder()
	if err != nil {
		return nil, err
	}
	return &JournalEntryPostedV2Relay{pub: pub, decoder: dec}, nil
}

// Name returns the unique consumer handler name.
func (r *JournalEntryPostedV2Relay) Name() string {
	return "ledger_journal_entry_posted_v2_outbound_relay"
}

// React maps JournalEntryPosted (v1 upcasted or v2) to the v2 Protobuf integration contract and publishes.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *JournalEntryPostedV2Relay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "JournalEntryPosted" {
		return nil
	}
	ev, err := r.decoder.Decode(pe)
	if err != nil {
		return fmt.Errorf("decode JournalEntryPosted for v2 relay: %w", err)
	}
	j, ok := ev.(eventsv2.JournalEntryPosted)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}

	srcTransferID := ""
	if j.SourceTransferID != nil {
		srcTransferID = *j.SourceTransferID
	}
	reversesID := ""
	if j.ReversesEntryID != nil {
		reversesID = *j.ReversesEntryID
	}
	contract := &pbeventsv2.JournalEntryPosted{
		EntryId:          j.EntryID,
		SourceTransferId: srcTransferID,
		EntryType:        j.EntryType,
		ReversesEntryId:  reversesID,
		Currency:         j.Currency,
		TotalMinor:       j.TotalMinor,
		PostedAt:         timestamps.FromTime(j.PostedAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal JournalEntryPosted v2 contract: %w", err)
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.SetContext(context.WithoutCancel(ctx))
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.TopicJournalEntryPostedV2,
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
	return r.pub.Publish(public.TopicJournalEntryPostedV2, msg)
}
