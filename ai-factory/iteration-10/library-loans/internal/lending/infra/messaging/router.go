package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	natsgo "github.com/nats-io/nats.go"

	pubevents "library-loans/internal/lending/public/events"
)

type NATSConfig struct {
	URL         string
	QueuePrefix string
}

// EnsureStreams creates the durable LENDING JetStream stream covering all
// lending.> subjects so canonical dotted Watermill topic names work with NATS
// JetStream stream naming constraints.
func EnsureStreams(natsURL string) error {
	nc, err := natsgo.Connect(natsURL)
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("init jetstream: %w", err)
	}
	if _, err := js.StreamInfo("LENDING"); err == nil {
		return nil
	}
	_, err = js.AddStream(&natsgo.StreamConfig{
		Name:     "LENDING",
		Subjects: []string{"lending.>"},
		Storage:  natsgo.FileStorage,
	})
	if err != nil && !strings.Contains(err.Error(), "already in use") {
		return fmt.Errorf("add LENDING stream: %w", err)
	}
	return nil
}

func durableName(prefix, topic string) string {
	return prefix + "_" + strings.ReplaceAll(topic, ".", "_")
}

func NewNATSPublisher(cfg NATSConfig, logger watermill.LoggerAdapter) (*nats.Publisher, error) {
	if err := EnsureStreams(cfg.URL); err != nil {
		return nil, err
	}
	return nats.NewPublisher(nats.PublisherConfig{
		URL: cfg.URL,
		JetStream: nats.JetStreamConfig{
			AutoProvision: false,
		},
		Marshaler: &nats.NATSMarshaler{},
	}, logger)
}

func NewNATSSubscriber(cfg NATSConfig, durable string, logger watermill.LoggerAdapter) (*nats.Subscriber, error) {
	if err := EnsureStreams(cfg.URL); err != nil {
		return nil, err
	}
	return nats.NewSubscriber(nats.SubscriberConfig{
		URL:              cfg.URL,
		QueueGroupPrefix: cfg.QueuePrefix,
		JetStream: nats.JetStreamConfig{
			AutoProvision:     false,
			DurablePrefix:     durable,
			DurableCalculator: durableName,
			SubscribeOptions: []natsgo.SubOpt{
				natsgo.AckExplicit(),
			},
		},
		Unmarshaler:  &nats.NATSMarshaler{},
		CloseTimeout: 10 * time.Second,
	}, logger)
}

// NewOutboxForwarder creates an isolated forwarder.Forwarder relaying rows from
// outbox_messages to the NATS JetStream publisher. It runs in its own Watermill
// router/loop, completely isolated from subscriber retry/poison middleware.
func NewOutboxForwarder(pool *pgxpool.Pool, brokerPub message.Publisher, logger watermill.LoggerAdapter) (*forwarder.Forwarder, error) {
	sqlSub, err := sql.NewSubscriber(
		sql.BeginnerFromPgx(pool),
		sql.SubscriberConfig{
			ConsumerGroup:    OutboxConsumerGroup,
			SchemaAdapter:    NewOutboxSchema(),
			OffsetsAdapter:   NewOffsetsAdapter(),
			InitializeSchema: false,
			PollInterval:     100 * time.Millisecond,
			ResendInterval:   1 * time.Second,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create sql outbox subscriber: %w", err)
	}
	return forwarder.NewForwarder(sqlSub, brokerPub, logger, forwarder.Config{
		ForwarderTopic: OutboxForwarderTopic,
	})
}

// AttachSubscriberMiddlewares mounts per-handler middleware outermost-first:
// PoisonQueueWithFilter -> Retry -> Recoverer.
func AttachSubscriberMiddlewares(h *message.Handler, poisonPub message.Publisher) error {
	poison, err := middleware.PoisonQueueWithFilter(poisonPub, pubevents.TopicPoison, func(err error) bool {
		if err == nil {
			return false
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	retry := middleware.Retry{
		MaxRetries:      4,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     2 * time.Second,
		Multiplier:      2.0,
		ShouldRetry: func(params middleware.RetryParams) bool {
			if params.Err == nil {
				return false
			}
			if errors.Is(params.Err, context.Canceled) || errors.Is(params.Err, context.DeadlineExceeded) {
				return false
			}
			if failure.IsPermanent(params.Err) || command.IsRejected(params.Err) {
				return false
			}
			return true
		},
	}
	h.AddMiddleware(poison, retry.Middleware, middleware.Recoverer)
	return nil
}
