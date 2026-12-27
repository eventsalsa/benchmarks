package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/nats-io/nats.go"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"

	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
)

const (
	defaultSubscriberAckWait   = 30 * time.Second
	defaultSubscriberCloseWait = 10 * time.Second
	defaultMaxBrokerRetries    = 3
)

// EnsureJetStreamStreams creates the reception and consultations JetStream streams idempotently.
func EnsureJetStreamStreams(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Timeout(5*time.Second))
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return fmt.Errorf("init jetstream context: %w", err)
	}

	streams := []*nats.StreamConfig{
		{
			Name:      "RECEPTION_EVENTS",
			Subjects:  []string{recpublic.BoundedContext + ".integration.>"},
			Storage:   nats.FileStorage,
			Retention: nats.LimitsPolicy,
		},
		{
			Name:      "CONSULTATIONS_EVENTS",
			Subjects:  []string{conpublic.BoundedContext + ".integration.>"},
			Storage:   nats.FileStorage,
			Retention: nats.LimitsPolicy,
		},
	}
	for _, sc := range streams {
		if _, err := js.StreamInfo(sc.Name); errors.Is(err, nats.ErrStreamNotFound) {
			if _, addErr := js.AddStream(sc); addErr != nil && !errors.Is(addErr, nats.ErrStreamNameAlreadyInUse) {
				return fmt.Errorf("add jetstream stream %s: %w", sc.Name, addErr)
			}
		} else if err != nil {
			return fmt.Errorf("inspect jetstream stream %s: %w", sc.Name, err)
		}
	}
	return nil
}

func newNATSPublisher(natsURL string, logger watermill.LoggerAdapter) (message.Publisher, error) {
	return wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: &wmnats.NATSMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			AutoProvision: false,
			TrackMsgID:    false,
		},
	}, logger)
}

func newNATSSubscriber(natsURL, durablePrefix string, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmnats.NewSubscriber(wmnats.SubscriberConfig{
		URL:              natsURL,
		QueueGroupPrefix: durablePrefix,
		SubscribersCount: 1,
		CloseTimeout:     defaultSubscriberCloseWait,
		AckWaitTimeout:   defaultSubscriberAckWait,
		Unmarshaler:      &wmnats.NATSMarshaler{},
		JetStream: wmnats.JetStreamConfig{
			AutoProvision: false,
			DurablePrefix: durablePrefix,
			DurableCalculator: func(prefix, topic string) string {
				return prefix + "_" + strings.ReplaceAll(topic, ".", "_")
			},
			SubscribeOptions: []nats.SubOpt{nats.DeliverAll(), nats.ManualAck()},
		},
	}, logger)
}

func newRetryMiddleware() middleware.Retry {
	return middleware.Retry{
		MaxRetries:          defaultMaxBrokerRetries,
		InitialInterval:     50 * time.Millisecond,
		MaxInterval:         500 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.25,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil &&
				!errors.Is(p.Err, context.Canceled) &&
				!errors.Is(p.Err, context.DeadlineExceeded) &&
				!command.IsRejected(p.Err) &&
				!failure.IsPermanent(p.Err)
		},
	}
}

type slogWatermillAdapter struct {
	logger *slog.Logger
}

func (a slogWatermillAdapter) Error(msg string, err error, fields watermill.LogFields) {
	a.logger.Error(msg, "error", err, "fields", map[string]any(fields))
}

func (a slogWatermillAdapter) Info(msg string, fields watermill.LogFields) {
	a.logger.Info(msg, "fields", map[string]any(fields))
}

func (a slogWatermillAdapter) Debug(msg string, fields watermill.LogFields) {
	a.logger.Debug(msg, "fields", map[string]any(fields))
}

func (a slogWatermillAdapter) Trace(msg string, fields watermill.LogFields) {
	a.logger.Debug(msg, "fields", map[string]any(fields))
}

func (a slogWatermillAdapter) With(fields watermill.LogFields) watermill.LoggerAdapter {
	return a
}

// NewWatermillLogger adapts slog.Logger to watermill.LoggerAdapter.
func NewWatermillLogger(logger *slog.Logger) watermill.LoggerAdapter {
	return slogWatermillAdapter{logger: logger}
}
