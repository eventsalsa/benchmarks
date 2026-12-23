package subscribers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"eventsalsa.dev/consumer/failure"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"

	"example.com/treasury-ledger/internal/component/transfers/infra/gateways"
	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
)

// ContextHook optionally enriches the message context before an external call (used for test tracing).
type ContextHook func(ctx context.Context, msg *message.Message) context.Context

// NotificationWorker delivers settlement notifications to the customer notifier.
type NotificationWorker struct {
	gateway    *gateways.CustomerNotifierGateway
	prepareCtx ContextHook
}

// NewNotificationWorker creates the settlement notification worker.
func NewNotificationWorker(gateway *gateways.CustomerNotifierGateway) *NotificationWorker {
	return &NotificationWorker{gateway: gateway}
}

// WithContextHook installs an optional context decorator.
func (w *NotificationWorker) WithContextHook(hook ContextHook) *NotificationWorker {
	w.prepareCtx = hook
	return w
}

// HandleMessage implements the Watermill consumer handler.
func (w *NotificationWorker) HandleMessage(msg *message.Message) error {
	envelope, err := cqrsmessaging.ParseFromMap(map[string]string(msg.Metadata))
	if err != nil {
		return failure.Permanent(fmt.Errorf("invalid notification metadata: %w", err))
	}
	if envelope.Kind != cqrsmessaging.KindEvent ||
		envelope.Scope != cqrsmessaging.ScopeInternal ||
		envelope.BC != "transfers" ||
		envelope.Type != transfermessaging.TopicSettlementNotificationV1 ||
		envelope.ContentType != cqrsmessaging.ContentTypeJSON ||
		envelope.Encryption != cqrsmessaging.EncryptionNone {
		return failure.Permanent(fmt.Errorf("unexpected notification envelope"))
	}
	var payload transfermessaging.SettlementNotificationRequested
	if err := json.Unmarshal(msg.Payload, &payload); err != nil {
		return failure.Permanent(fmt.Errorf("decode notification payload: %w", err))
	}
	if err := validateNotification(payload); err != nil {
		return failure.Permanent(err)
	}
	ctx := msg.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if w.prepareCtx != nil {
		ctx = w.prepareCtx(ctx, msg)
	}
	return w.gateway.NotifySettlement(ctx, gateways.SettlementNotification{
		NotificationID: payload.NotificationID,
		TransferID:     payload.TransferID,
		CustomerID:     payload.CustomerID,
		Template:       payload.Template,
		AmountMinor:    payload.AmountMinor,
		Currency:       payload.Currency,
		SettledAt:      payload.SettledAt,
	})
}

func validateNotification(payload transfermessaging.SettlementNotificationRequested) error {
	if strings.TrimSpace(payload.NotificationID) == "" ||
		payload.NotificationID != payload.TransferID ||
		strings.TrimSpace(payload.TransferID) == "" ||
		strings.TrimSpace(payload.CustomerID) == "" ||
		payload.AmountMinor <= 0 ||
		!validCurrency(payload.Currency) ||
		payload.SettledAt.IsZero() ||
		payload.Template != transfermessaging.TemplateTransferSettled {
		return fmt.Errorf("invalid notification payload")
	}
	return nil
}

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for i := 0; i < len(currency); i++ {
		if currency[i] < 'A' || currency[i] > 'Z' {
			return false
		}
	}
	return true
}
