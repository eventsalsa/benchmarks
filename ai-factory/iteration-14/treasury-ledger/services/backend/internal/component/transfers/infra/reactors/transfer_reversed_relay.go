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

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	pbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// TransferReversedRelay relays TransferReversed events onto transfers.integration.transfer_reversed.v1.
type TransferReversedRelay struct {
	codec *persistence.TransferEventCodec
	pub   message.Publisher
}

var _ consumer.Reactor = (*TransferReversedRelay)(nil)

// NewTransferReversedRelay constructs a TransferReversedRelay.
func NewTransferReversedRelay(codec *persistence.TransferEventCodec, pub message.Publisher) (*TransferReversedRelay, error) {
	if codec == nil || pub == nil {
		return nil, errors.New("transfers reactors: codec and publisher are required")
	}
	return &TransferReversedRelay{codec: codec, pub: pub}, nil
}

// Name returns the unique consumer handler name.
func (r *TransferReversedRelay) Name() string {
	return "transfers_reversed_outbound_relay"
}

// React maps TransferReversed to its non-sensitive Protobuf integration contract and publishes.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *TransferReversedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferReversed" {
		return nil
	}
	ev, err := r.codec.DecodeRedacted(ctx, pe)
	if err != nil {
		return fmt.Errorf("decode TransferReversed: %w", err)
	}
	rev, ok := ev.(eventsv1.TransferReversed)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}

	contract := &pbeventsv1.TransferReversed{
		TransferId:             rev.TransferID,
		OriginalJournalEntryId: rev.OriginalJournalEntryID,
		SourceAccountId:        rev.SourceAccountID,
		DestinationAccountId:   rev.DestinationAccountID,
		AmountMinor:            rev.AmountMinor,
		Currency:               rev.Currency,
		ReversedBy:             rev.ReversedBy,
		Reason:                 rev.Reason,
		ReversedAt:             timestamps.FromTime(rev.ReversedAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal TransferReversed contract: %w", err)
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.SetContext(context.WithoutCancel(ctx))
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.TopicTransferReversed,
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
	return r.pub.Publish(public.TopicTransferReversed, msg)
}
