package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	contractsv1 "example.com/treasury-ledger/internal/component/transfers/public/events/v1"
	contractsv2 "example.com/treasury-ledger/internal/component/transfers/public/events/v2"
)

// SettlementFanoutReactor atomically writes ledger and notification triggers for a settlement.
type SettlementFanoutReactor struct {
	codec  *transferpersistence.EventCodec
	logger watermill.LoggerAdapter
}

// NewSettlementFanoutReactor creates the settlement fan-out TxReactor.
func NewSettlementFanoutReactor(codec *transferpersistence.EventCodec, logger watermill.LoggerAdapter) *SettlementFanoutReactor {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &SettlementFanoutReactor{codec: codec, logger: logger}
}

// Name returns the stable consumer handler name.
func (r *SettlementFanoutReactor) Name() string {
	return "transfers.settlement_fanout"
}

// React writes both downstream trigger messages and the checkpoint in one transaction.
func (r *SettlementFanoutReactor) React(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	if event.EventType != "TransferSettled" {
		return nil
	}
	decoded, err := r.codec.Decode(ctx, tx, []store.PersistedEvent{event})
	if err != nil {
		return classifyDecodeError(fmt.Errorf("decode TransferSettled event: %w", err))
	}
	if len(decoded) != 1 {
		return failure.Permanent(errUnexpectedEventCount(decoded))
	}
	settled, ok := decoded[0].(domainv1.TransferSettled)
	if !ok {
		return failure.Permanent(errUnexpectedEventType(decoded[0]))
	}

	settledAt := timestamppb.New(settled.SettledAt)
	if settledAt == nil || !settledAt.IsValid() {
		return failure.Permanent(fmt.Errorf("settled_at is invalid"))
	}
	debitAccount := "customer_funds:" + settled.CustomerID
	creditAccount := "settlement_clearing:" + settled.Currency
	contract := &contractsv1.TransferSettled{
		TransferId:      settled.TransferID,
		DebitAccountId:  debitAccount,
		CreditAccountId: creditAccount,
		AmountMinor:     settled.AmountMinor,
		Currency:        settled.Currency,
		SettledAt:       settledAt,
	}
	contractPayload, err := proto.Marshal(contract)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal transfer settled v1 contract: %w", err))
	}
	contractV2 := &contractsv2.TransferSettled{
		TransferId:        settled.TransferID,
		CustomerId:        settled.CustomerID,
		DebitAccount:      debitAccount,
		CreditAccount:     creditAccount,
		AmountMinor:       settled.AmountMinor,
		Currency:          settled.Currency,
		ProviderReference: settled.ProviderReference,
		ProviderEventId:   settled.ProviderEventID,
		SettledAt:         settledAt,
	}
	contractV2Payload, err := proto.Marshal(contractV2)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal transfer settled v2 contract: %w", err))
	}

	notification := transfermessaging.SettlementNotificationRequested{
		NotificationID: settled.TransferID,
		TransferID:     settled.TransferID,
		CustomerID:     settled.CustomerID,
		Template:       transfermessaging.TemplateTransferSettled,
		AmountMinor:    settled.AmountMinor,
		Currency:       settled.Currency,
		SettledAt:      settled.SettledAt,
	}
	notificationPayload, err := json.Marshal(notification)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal settlement notification: %w", err))
	}

	traceID := cqrs.TraceIDFromContext(ctx)
	if traceID == "" && event.TraceID.Valid {
		traceID = event.TraceID.String
	}
	eventID := event.EventID.String()

	contractEnvelope := cqrsmessaging.Envelope{
		Kind:        cqrsmessaging.KindEvent,
		Scope:       cqrsmessaging.ScopeContract,
		Type:        transferspublic.TopicTransferSettledV1,
		BC:          "transfers",
		ContentType: cqrsmessaging.ContentTypeProtobuf,
		TraceID:     traceID,
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  cqrsmessaging.EncryptionNone,
	}
	contractMessage, err := buildMessage(contractPayload, contractEnvelope, event)
	if err != nil {
		return failure.Permanent(err)
	}
	contractV2Envelope := contractEnvelope
	contractV2Envelope.Type = transferspublic.TopicTransferSettledV2
	contractV2Message, err := buildMessage(contractV2Payload, contractV2Envelope, event)
	if err != nil {
		return failure.Permanent(err)
	}
	notificationMessage, err := buildMessage(notificationPayload, cqrsmessaging.Envelope{
		Kind:        cqrsmessaging.KindEvent,
		Scope:       cqrsmessaging.ScopeInternal,
		Type:        transfermessaging.TopicSettlementNotificationV1,
		BC:          "transfers",
		ContentType: cqrsmessaging.ContentTypeJSON,
		TraceID:     traceID,
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  cqrsmessaging.EncryptionNone,
	}, event)
	if err != nil {
		return failure.Permanent(err)
	}

	publisher, err := transfermessaging.NewTxOutboxPublisher(tx, r.logger)
	if err != nil {
		return err
	}
	defer func() { _ = publisher.Close() }()
	if err := publisher.Publish(transferspublic.TopicTransferSettledV1, contractMessage); err != nil {
		return err
	}
	if err := publisher.Publish(transferspublic.TopicTransferSettledV2, contractV2Message); err != nil {
		return err
	}
	if err := publisher.Publish(transfermessaging.TopicSettlementNotificationV1, notificationMessage); err != nil {
		return err
	}
	return nil
}

func buildMessage(payload []byte, envelope cqrsmessaging.Envelope, event store.PersistedEvent) (*message.Message, error) {
	msg := message.NewMessage(uuid.NewString(), payload)
	if err := envelope.ApplyToMap(map[string]string(msg.Metadata)); err != nil {
		return nil, err
	}
	transfermessaging.ApplySourceEventMetadata(msg, event)
	return msg, nil
}

type unexpectedEventCountError struct {
	count int
}

func (e unexpectedEventCountError) Error() string {
	return fmt.Sprintf("expected one decoded event, got %d", e.count)
}

func errUnexpectedEventCount(events []any) error {
	return unexpectedEventCountError{count: len(events)}
}

type unexpectedEventTypeError struct {
	event any
}

func (e unexpectedEventTypeError) Error() string {
	return fmt.Sprintf("unexpected decoded event type %T", e.event)
}

func errUnexpectedEventType(event any) error {
	return unexpectedEventTypeError{event: event}
}
