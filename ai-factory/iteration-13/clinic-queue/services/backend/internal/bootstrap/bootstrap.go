package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/ThreeDotsLabs/watermill/message"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/dlq"

	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

// CoreModule provides configuration, pools, crypto, buses, stores, codecs, projections, and auth verifier
// without starting network listeners or background daemons (reused by integration tests).
func CoreModule() fx.Option {
	return fx.Options(
		fx.Provide(
			newLogger,
			newAuthVerifier,
			newDBPools,
			newCryptoBundle,
			NewWatermillLogger,
			newCommandBus,
			newQueryBus,
			newReceptionStores,
			newReceptionKeyStore,
			newReceptionProjections,
			newReceptionOutboundPublisher,
			newConsultationsStores,
			newConsultationsKeyStore,
			newConsultationsProjections,
			newConsultationsOutboundPublisher,
			func() *Readiness { return &Readiness{} },
		),
		fx.Invoke(
			registerReceptionCQRS,
			registerConsultationsCQRS,
		),
	)
}

// Module wires the full production server composition root including JetStream and daemons.
func Module() fx.Option {
	return fx.Options(
		fx.Provide(config.LoadServer),
		CoreModule(),
		fx.Provide(
			newPublisherLifecycle,
			newReceptionWorkers,
			newConsultationsWorkers,
		),
		fx.Invoke(startWorkers),
	)
}

func newLogger(cfg config.ServerConfig) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
}

func newAuthVerifier(cfg config.ServerConfig) (*auth.Verifier, error) {
	return auth.NewVerifier(cfg.AuthPublicKeyPEM, cfg.AuthIssuer, cfg.AuthAudience)
}

func newPublisherLifecycle(lc fx.Lifecycle, cfg config.ServerConfig, logger *slog.Logger) (message.Publisher, error) {
	if err := EnsureJetStreamStreams(cfg.NATSURL.Value()); err != nil {
		return nil, err
	}
	pub, err := newNATSPublisher(cfg.NATSURL.Value(), NewWatermillLogger(logger))
	if err != nil {
		return nil, fmt.Errorf("init nats publisher: %w", err)
	}
	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			return pub.Close()
		},
	})
	return pub, nil
}

// NewNATSRedriver constructs a real NATS JetStream dlq.Redriver for cmd/dlq.
func NewNATSRedriver(schema, natsURL string, logger *slog.Logger) (dlq.Redriver, func() error, error) {
	if err := EnsureJetStreamStreams(natsURL); err != nil {
		return nil, nil, err
	}
	pub, err := newNATSPublisher(natsURL, NewWatermillLogger(logger))
	if err != nil {
		return nil, nil, fmt.Errorf("init redriver nats publisher: %w", err)
	}
	var redriver dlq.Redriver
	switch schema {
	case "consultations":
		redriver = conmsg.NewWatermillRedriver(pub)
	default:
		redriver = recmsg.NewWatermillRedriver(pub)
	}
	return redriver, pub.Close, nil
}

type funcCmdHandler[C any] struct {
	fn func(context.Context, C) error
}

func (f funcCmdHandler[C]) Handle(ctx context.Context, cmd C) error { return f.fn(ctx, cmd) }

func commandHandlerFunc[C any](fn func(context.Context, C) error) command.Handler[C] {
	return funcCmdHandler[C]{fn: fn}
}

type funcQueryHandler[Q any, R any] struct {
	fn func(context.Context, Q) (R, error)
}

func (f funcQueryHandler[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f.fn(ctx, q) }

func queryHandlerFunc[Q any, R any](fn func(context.Context, Q) (R, error)) query.Handler[Q, R] {
	return funcQueryHandler[Q, R]{fn: fn}
}
