package reactors

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	pbeventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// CustomerReversalNotifiedRelay relays TransferReversalConfirmed onto transfers.integration.customer_reversal_notified.v1.
type CustomerReversalNotifiedRelay struct {
	db    cqrspostgres.DBTX
	codec *persistence.TransferEventCodec
	pub   message.Publisher
}

var _ consumer.Reactor = (*CustomerReversalNotifiedRelay)(nil)

// NewCustomerReversalNotifiedRelay constructs a CustomerReversalNotifiedRelay.
func NewCustomerReversalNotifiedRelay(
	db cqrspostgres.DBTX,
	codec *persistence.TransferEventCodec,
	pub message.Publisher,
) (*CustomerReversalNotifiedRelay, error) {
	if db == nil || codec == nil || pub == nil {
		return nil, errors.New("transfers reactors: db, codec, and publisher are required")
	}
	return &CustomerReversalNotifiedRelay{db: db, codec: codec, pub: pub}, nil
}

// Name returns the unique consumer handler name.
func (r *CustomerReversalNotifiedRelay) Name() string {
	return "transfers_customer_reversal_notified_outbound_relay"
}

// React maps TransferReversalConfirmed to CustomerReversalNotified (with non-sensitive last4) and publishes.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor interface.
func (r *CustomerReversalNotifiedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.EventType != "TransferReversalConfirmed" {
		return nil
	}
	ev, err := r.codec.DecodeRedacted(ctx, pe)
	if err != nil {
		return fmt.Errorf("decode TransferReversalConfirmed: %w", err)
	}
	c, ok := ev.(eventsv1.TransferReversalConfirmed)
	if !ok {
		return fmt.Errorf("unexpected event type %T", ev)
	}

	var last4, origEntryID string
	if err := r.db.QueryRow(ctx, `
		SELECT destination_account_last4, journal_entry_id
		FROM transfers.transfer_summaries
		WHERE transfer_id = $1
	`, c.TransferID).Scan(&last4, &origEntryID); err != nil {
		return fmt.Errorf("load summary fields for reversal notification %s: %w", c.TransferID, err)
	}

	contract := &pbeventsv1.CustomerReversalNotified{
		TransferId:              c.TransferID,
		ReversalJournalEntryId:  c.ReversalJournalEntryID,
		OriginalJournalEntryId:  origEntryID,
		AmountMinor:             c.AmountMinor,
		Currency:                c.Currency,
		DestinationAccountLast4: last4,
		ConfirmedAt:             timestamps.FromTime(c.ConfirmedAt),
	}
	payload, err := proto.Marshal(contract)
	if err != nil {
		return fmt.Errorf("marshal CustomerReversalNotified contract: %w", err)
	}

	msg := message.NewMessage(pe.EventID.String(), payload)
	msg.SetContext(context.WithoutCancel(ctx))
	env := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        public.TopicCustomerReversalNotified,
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
	return r.pub.Publish(public.TopicCustomerReversalNotified, msg)
}
