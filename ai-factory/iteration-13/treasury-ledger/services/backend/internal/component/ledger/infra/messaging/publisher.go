// Package messaging implements NATS JetStream publishing, consumer middleware,
// and durable DLQ helpers for the ledger bounded context.
package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	ledgereventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/events/v1"
)

const bcName = "ledger"

// JournalEntryPostedPublisher defines the outbound ACL seam for publishing
// ledger.integration.journal_entry_posted.v1.
type JournalEntryPostedPublisher interface {
	PublishJournalEntryPosted(ctx context.Context, eventID string, ev eventsv1.JournalEntryPosted, traceID, causationID string) error
}

// NATSJournalEntryPostedPublisher encodes JournalEntryPosted as Protobuf with
// canonical headers and publishes to NATS JetStream.
type NATSJournalEntryPostedPublisher struct {
	pub message.Publisher
}

var _ JournalEntryPostedPublisher = (*NATSJournalEntryPostedPublisher)(nil)

// NewNATSJournalEntryPostedPublisher constructs a publisher backed by Watermill NATS JetStream.
func NewNATSJournalEntryPostedPublisher(pub message.Publisher) (*NATSJournalEntryPostedPublisher, error) {
	if pub == nil {
		return nil, fmt.Errorf("ledger publisher: pub must not be nil")
	}
	return &NATSJournalEntryPostedPublisher{pub: pub}, nil
}

// PublishJournalEntryPosted publishes the integration contract with canonical headers.
func (p *NATSJournalEntryPostedPublisher) PublishJournalEntryPosted(ctx context.Context, eventID string, ev eventsv1.JournalEntryPosted, traceID, causationID string) error {
	pb := &ledgereventsv1.JournalEntryPosted{
		JournalEntryId:  ev.JournalEntryID,
		TransferId:      ev.TransferID,
		DebitAccountId:  ev.DebitAccountID,
		CreditAccountId: ev.CreditAccountID,
		AmountMinor:     ev.AmountMinor,
		Currency:        ev.Currency,
		ProviderRef:     ev.ProviderRef,
		PostedAt:        timestamppb.New(ev.PostedAt.UTC()),
	}
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal JournalEntryPosted contract: %w", err)
	}

	env := cqrsmsg.Envelope{
		Kind:        cqrsmsg.KindEvent,
		Scope:       cqrsmsg.ScopeContract,
		Type:        ledgereventsv1.TopicJournalEntryPosted,
		BC:          bcName,
		ContentType: cqrsmsg.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     eventID,
		Encryption:  cqrsmsg.EncryptionNone,
	}

	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply canonical envelope headers: %w", err)
	}
	return p.pub.Publish(ledgereventsv1.TopicJournalEntryPosted, msg)
}

// JournalEntryReversedPublisher defines the outbound ACL seam for publishing
// ledger.integration.journal_entry_reversed.v1.
type JournalEntryReversedPublisher interface {
	PublishJournalEntryReversed(ctx context.Context, eventID string, ev eventsv1.ReversalJournalEntryPosted, traceID, causationID string) error
}

// NATSJournalEntryReversedPublisher encodes ReversalJournalEntryPosted as Protobuf
// with canonical headers and publishes to NATS JetStream.
type NATSJournalEntryReversedPublisher struct {
	pub message.Publisher
}

var _ JournalEntryReversedPublisher = (*NATSJournalEntryReversedPublisher)(nil)

// NewNATSJournalEntryReversedPublisher constructs a publisher backed by Watermill NATS JetStream.
func NewNATSJournalEntryReversedPublisher(pub message.Publisher) (*NATSJournalEntryReversedPublisher, error) {
	if pub == nil {
		return nil, fmt.Errorf("ledger reversed publisher: pub must not be nil")
	}
	return &NATSJournalEntryReversedPublisher{pub: pub}, nil
}

// PublishJournalEntryReversed publishes the reversal integration contract with canonical headers.
func (p *NATSJournalEntryReversedPublisher) PublishJournalEntryReversed(ctx context.Context, eventID string, ev eventsv1.ReversalJournalEntryPosted, traceID, causationID string) error {
	pb := &ledgereventsv1.JournalEntryReversed{
		JournalEntryId:  ev.JournalEntryID,
		TransferId:      ev.TransferID,
		DebitAccountId:  ev.DebitAccountID,
		CreditAccountId: ev.CreditAccountID,
		AmountMinor:     ev.AmountMinor,
		Currency:        ev.Currency,
		ProviderRef:     ev.ProviderRef,
		ReversedBy:      ev.ReversedBy,
		Reason:          ev.Reason,
		PostedAt:        timestamppb.New(ev.PostedAt.UTC()),
	}
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal JournalEntryReversed contract: %w", err)
	}

	env := cqrsmsg.Envelope{
		Kind:        cqrsmsg.KindEvent,
		Scope:       cqrsmsg.ScopeContract,
		Type:        ledgereventsv1.TopicJournalEntryReversed,
		BC:          bcName,
		ContentType: cqrsmsg.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: causationID,
		EventID:     eventID,
		Encryption:  cqrsmsg.EncryptionNone,
	}

	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply canonical envelope headers: %w", err)
	}
	return p.pub.Publish(ledgereventsv1.TopicJournalEntryReversed, msg)
}
