package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	payoutscqrs "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/cqrs"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/gateways"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/messaging"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
	payoutsprojections "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/projections"
	payoutsreactors "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/reactors"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/subscribers"
)

type payoutsStack struct {
	commands *command.Bus
	queries  *query.Bus
	daemons  []*consumer.Daemon
	router   *message.Router
}

func buildPayoutsStack(
	pool *pgxpool.Pool,
	rawPublisher message.Publisher,
	transport message.Subscriber,
	opts Options,
) (*payoutsStack, error) {
	rawStore := persistence.NewEventStore()
	eventStore := store.EventStore(rawStore)
	if opts.WrapPayoutsEventStore != nil {
		eventStore = opts.WrapPayoutsEventStore(rawStore)
	}

	adapter, err := persistence.NewAdapter(pool, eventStore)
	if err != nil {
		return nil, err
	}

	commands, err := newCommandBus(payoutscqrs.ClassifyError, opts.PayoutsCommandMiddlewares)
	if err != nil {
		return nil, err
	}
	payoutscqrs.RegisterCommandHandlers(commands, adapter)

	queries, err := newQueryBus()
	if err != nil {
		return nil, err
	}
	payoutscqrs.NewQueryHandlers(pool, payoutsprojections.NewPayoutLedgerReader()).Register(queries)

	gateway := gateways.NewBankPayoutGateway(opts.GatewayBaseURL, opts.GatewayHTTPClient)
	loader := persistence.NewStateLoader(pool, rawStore)

	bankPolicy := consumer.Reactor(payoutsreactors.NewBankPayoutPolicy(commands, gateway, loader))
	if opts.WrapBankPayoutPolicy != nil {
		bankPolicy = opts.WrapBankPayoutPolicy(bankPolicy)
	}
	recoveryPolicy := consumer.Reactor(payoutsreactors.NewPayoutRecoveryPolicy(commands))
	if opts.WrapPayoutRecoveryPolicy != nil {
		recoveryPolicy = opts.WrapPayoutRecoveryPolicy(recoveryPolicy)
	}
	ledgerProjection := consumer.TxProjection(payoutsprojections.NewPayoutLedgerProjection())
	if opts.WrapPayoutLedgerProjection != nil {
		ledgerProjection = opts.WrapPayoutLedgerProjection(ledgerProjection)
	}

	poisonHandler := consumer.PoisonHandler(func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		deadLetter := DeadLetter{
			HandlerName: handlerName,
			Events:      events,
			Cause:       cause,
		}
		slog.ErrorContext(ctx, "payout event dead-lettered",
			"handler_name", handlerName,
			"topic", messaging.TopicPayoutsDLQ,
			"event_count", len(events),
			"event_ids", deadLetterEventIDs(events),
			"cause", cause,
		)

		var publishErr error
		encoded, marshalErr := json.Marshal(newDeadLetterPayload(handlerName, events, cause))
		if marshalErr != nil {
			publishErr = fmt.Errorf("marshal payout dead letter: %w", marshalErr)
			slog.ErrorContext(ctx, "marshal payout dead letter failed", "handler_name", handlerName, "error", marshalErr)
		} else {
			msg := message.NewMessageWithContext(
				ctx,
				fmt.Sprintf("dlq-%s-%d", handlerName, time.Now().UTC().UnixNano()),
				encoded,
			)
			msg.Metadata.Set("handler_name", handlerName)
			if err := rawPublisher.Publish(messaging.TopicPayoutsDLQ, msg); err != nil {
				publishErr = fmt.Errorf("publish payout dead letter: %w", err)
				slog.ErrorContext(ctx, "publish payout dead letter failed", "handler_name", handlerName, "topic", messaging.TopicPayoutsDLQ, "error", err)
			}
		}

		if opts.OnDeadLetter != nil {
			opts.OnDeadLetter(deadLetter)
		}
		return publishErr
	})

	payoutsRegistry := consumer.NewRegistry()
	if err := payoutsRegistry.AddReactor(
		bankPolicy,
		consumer.OnStreamTypes(persistence.StreamType),
		consumer.OnEventTypes("PayoutQueued", "PayoutRetried"),
		consumer.WithMaxRetries(2),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, err
	}
	if err := payoutsRegistry.AddReactor(
		recoveryPolicy,
		consumer.OnStreamTypes(persistence.StreamType),
		consumer.OnEventTypes("PayoutDeferred"),
	); err != nil {
		return nil, err
	}
	if err := payoutsRegistry.AddTxProjection(
		ledgerProjection,
		consumer.OnStreamTypes(persistence.StreamType),
		consumer.WithStartFromBeginning(),
	); err != nil {
		return nil, err
	}

	subscriberHandler := messaging.SubscriberHandler(subscribers.NewExpenseApprovedHandler(commands).Handle)
	if opts.WrapExpenseApprovedSubscriberHandler != nil {
		subscriberHandler = opts.WrapExpenseApprovedSubscriberHandler(subscriberHandler)
	}

	router, err := messaging.NewRouter(messaging.RouterConfig{
		Publisher:  rawPublisher,
		Subscriber: transport,
		Handler:    subscriberHandler,
	})
	if err != nil {
		return nil, err
	}

	payoutsDaemon := consumer.New(pool, rawStore, payoutsRegistry, consumerDaemonOptions("payouts")...)

	return &payoutsStack{
		commands: commands,
		queries:  queries,
		daemons:  []*consumer.Daemon{payoutsDaemon},
		router:   router,
	}, nil
}

type deadLetterPayload struct {
	HandlerName string            `json:"handler_name"`
	Cause       string            `json:"cause"`
	Events      []deadLetterEvent `json:"events"`
}

type deadLetterEvent struct {
	EventID        string          `json:"event_id"`
	EventType      string          `json:"event_type"`
	StreamType     string          `json:"stream_type"`
	StreamID       string          `json:"stream_id"`
	EventVersion   int             `json:"event_version"`
	StreamVersion  int64           `json:"stream_version"`
	GlobalPosition int64           `json:"global_position"`
	CausationID    string          `json:"causation_id,omitempty"`
	TraceID        string          `json:"trace_id,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
}

func newDeadLetterPayload(handlerName string, events []store.PersistedEvent, cause error) deadLetterPayload {
	payload := deadLetterPayload{
		HandlerName: handlerName,
		Events:      make([]deadLetterEvent, 0, len(events)),
	}
	if cause != nil {
		payload.Cause = cause.Error()
	}
	for _, event := range events {
		payload.Events = append(payload.Events, deadLetterEvent{
			EventID:        event.EventID.String(),
			EventType:      event.EventType,
			StreamType:     event.StreamType,
			StreamID:       event.StreamID,
			EventVersion:   event.EventVersion,
			StreamVersion:  event.StreamVersion,
			GlobalPosition: event.GlobalPosition,
			CausationID:    nullableString(event.CausationID),
			TraceID:        nullableString(event.TraceID),
			Metadata:       deadLetterMetadata(event.Metadata),
		})
	}
	return payload
}

func deadLetterEventIDs(events []store.PersistedEvent) []string {
	ids := make([]string, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.EventID.String())
	}
	return ids
}

func nullableString(value store.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func deadLetterMetadata(raw []byte) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	if json.Valid(raw) {
		return append(json.RawMessage(nil), raw...)
	}
	encoded, err := json.Marshal(string(raw))
	if err != nil {
		return nil
	}
	return encoded
}
