// Package messaging implements outbound NATS JetStream publishing and DLQ
// helpers for the transfers bounded context.
package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrsmsg "eventsalsa.dev/cqrs/messaging"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	transferseventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/events/v1"
)

const bcName = "transfers"

// TransferSettledPublisher defines the outbound ACL seam for publishing
// transfers.integration.transfer_settled.v1.
type TransferSettledPublisher interface {
	PublishTransferSettled(ctx context.Context, eventID string, ev eventsv1.TransferSettled, traceID, causationID string) error
}

// NATSTransferSettledPublisher encodes TransferSettled as Protobuf with canonical
// eventsalsa.dev/cqrs/messaging headers and publishes to NATS JetStream.
// Sensitive banking numbers are completely omitted from the contract.
type NATSTransferSettledPublisher struct {
	pub message.Publisher
}

var _ TransferSettledPublisher = (*NATSTransferSettledPublisher)(nil)

// NewNATSTransferSettledPublisher constructs a publisher backed by Watermill NATS JetStream.
func NewNATSTransferSettledPublisher(pub message.Publisher) (*NATSTransferSettledPublisher, error) {
	if pub == nil {
		return nil, fmt.Errorf("transfers publisher: pub must not be nil")
	}
	return &NATSTransferSettledPublisher{pub: pub}, nil
}

// PublishTransferSettled publishes the integration contract with canonical headers.
func (p *NATSTransferSettledPublisher) PublishTransferSettled(ctx context.Context, eventID string, ev eventsv1.TransferSettled, traceID, causationID string) error {
	pb := &transferseventsv1.TransferSettled{
		TransferId:           ev.TransferID,
		SourceAccountId:      ev.SourceAccountID,
		DestinationAccountId: ev.DestinationAccountID,
		AmountMinor:          ev.AmountMinor,
		Currency:             ev.Currency,
		ProviderRef:          ev.ProviderRef,
		SettledAt:            timestamppb.New(ev.SettledAt.UTC()),
	}
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal TransferSettled contract: %w", err)
	}

	env := cqrsmsg.Envelope{
		Kind:        cqrsmsg.KindEvent,
		Scope:       cqrsmsg.ScopeContract,
		Type:        transferseventsv1.TopicTransferSettled,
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
	return p.pub.Publish(transferseventsv1.TopicTransferSettled, msg)
}

// TransferReversedPublisher defines the outbound ACL seam for publishing
// transfers.integration.transfer_reversed.v1.
type TransferReversedPublisher interface {
	PublishTransferReversed(ctx context.Context, eventID string, ev eventsv1.TransferReversed, traceID, causationID string) error
}

// NATSTransferReversedPublisher encodes TransferReversed as Protobuf with canonical
// eventsalsa.dev/cqrs/messaging headers and publishes to NATS JetStream.
// Sensitive banking numbers are completely omitted from the contract.
type NATSTransferReversedPublisher struct {
	pub message.Publisher
}

var _ TransferReversedPublisher = (*NATSTransferReversedPublisher)(nil)

// NewNATSTransferReversedPublisher constructs a publisher backed by Watermill NATS JetStream.
func NewNATSTransferReversedPublisher(pub message.Publisher) (*NATSTransferReversedPublisher, error) {
	if pub == nil {
		return nil, fmt.Errorf("transfers reversed publisher: pub must not be nil")
	}
	return &NATSTransferReversedPublisher{pub: pub}, nil
}

// PublishTransferReversed publishes the reversal integration contract with canonical headers.
func (p *NATSTransferReversedPublisher) PublishTransferReversed(ctx context.Context, eventID string, ev eventsv1.TransferReversed, traceID, causationID string) error {
	pb := &transferseventsv1.TransferReversed{
		TransferId:           ev.TransferID,
		SourceAccountId:      ev.SourceAccountID,
		DestinationAccountId: ev.DestinationAccountID,
		AmountMinor:          ev.AmountMinor,
		Currency:             ev.Currency,
		ProviderRef:          ev.ProviderRef,
		ReversedBy:           ev.ReversedBy,
		Reason:               ev.Reason,
		ReversedAt:           timestamppb.New(ev.ReversedAt.UTC()),
	}
	payload, err := proto.Marshal(pb)
	if err != nil {
		return fmt.Errorf("marshal TransferReversed contract: %w", err)
	}

	env := cqrsmsg.Envelope{
		Kind:        cqrsmsg.KindEvent,
		Scope:       cqrsmsg.ScopeContract,
		Type:        transferseventsv1.TopicTransferReversed,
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
	return p.pub.Publish(transferseventsv1.TopicTransferReversed, msg)
}
