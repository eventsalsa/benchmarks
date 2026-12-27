package bootstrap

import (
	"context"
	"log/slog"

	"github.com/ThreeDotsLabs/watermill"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	concqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	conpersist "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	recpersist "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/config"
)

// AppParams exposes wired CQRS buses and health dependencies to cmd/server.
type AppParams struct {
	fx.In
	CommandBus *command.Bus
	QueryBus   *query.Bus
	Pools      *Pools
	Workers    *Workers
}

type commandBusParams struct {
	fx.In
	Inner []command.Middleware `group:"command_middleware"`
}

// Module returns the fx composition root module for clinic-queue.
// Seams such as OutboxWriter and inner command middleware stay decoratable.
func Module(cfg config.ServerConfig, logger *slog.Logger) fx.Option {
	wmLogger := watermill.NewSlogLogger(logger)

	return fx.Options(
		fx.Supply(cfg, logger),
		fx.Supply(fx.Annotate(wmLogger, fx.As(new(watermill.LoggerAdapter)))),
		fx.Provide(
			func(lc fx.Lifecycle, c config.ServerConfig) (*Pools, error) {
				pools, err := NewPools(context.Background(), c)
				if err != nil {
					return nil, err
				}
				lc.Append(fx.Hook{
					OnStop: func(context.Context) error {
						pools.Close()
						return nil
					},
				})
				return pools, nil
			},
			NewEncryptionBundle,
			func(p commandBusParams) (*command.Bus, error) {
				return NewCommandBus(p.Inner...)
			},
			NewQueryBus,
			func(l watermill.LoggerAdapter) recpersist.OutboxWriter {
				return recmsg.NewWatermillOutboxWriter(l)
			},
			func(l watermill.LoggerAdapter) conpersist.OutboxWriter {
				return conmsg.NewWatermillOutboxWriter(l)
			},
			func(pools *Pools, enc *EncryptionBundle, outbox recpersist.OutboxWriter) *recpersist.PatientStore {
				return recpersist.NewPatientStore(pools.ReceptionRW, enc.Envelope, enc.ReceptionKeys, recpersist.NewBlindIndexer(enc.BlindIndexer), outbox, enc.CachingKeyring)
			},
			func(pools *Pools, enc *EncryptionBundle) *recpersist.PatientQueries {
				return recpersist.NewPatientQueries(pools.ReceptionRO, enc.Envelope, enc.ReceptionKeys)
			},
			func(pools *Pools, outbox recpersist.OutboxWriter) *recpersist.QueueStore {
				return recpersist.NewQueueStore(pools.ReceptionRW, outbox)
			},
			func(pools *Pools) *recpersist.QueueQueries {
				return recpersist.NewQueueQueries(pools.ReceptionRO)
			},
			func(pools *Pools, enc *EncryptionBundle) *recpersist.KioskCredentialStore {
				return recpersist.NewKioskCredentialStore(pools.ReceptionRW, enc.KioskCredentialHash)
			},
			func(pools *Pools) *recpersist.KioskCredentialQueries {
				return recpersist.NewKioskCredentialQueries(pools.ReceptionRO)
			},
			func(pools *Pools, enc *EncryptionBundle, outbox conpersist.OutboxWriter) *conpersist.ConsultationStore {
				return conpersist.NewConsultationStore(pools.ConsultationsRW, enc.Envelope, enc.ConsultationsKeys, outbox)
			},
			func(pools *Pools, enc *EncryptionBundle) *conpersist.PrivacyStore {
				return conpersist.NewPrivacyStore(pools.ConsultationsRW, enc.ConsultationsKeys, enc.CachingKeyring)
			},
			func(pools *Pools, enc *EncryptionBundle) *conpersist.ConsultationQueries {
				return conpersist.NewConsultationQueries(pools.ConsultationsRO, enc.Envelope, enc.ConsultationsKeys)
			},
			NewWorkers,
		),
		fx.Invoke(
			func(
				cmdBus *command.Bus,
				queryBus *query.Bus,
				patStore *recpersist.PatientStore,
				patQ *recpersist.PatientQueries,
				qStore *recpersist.QueueStore,
				qQ *recpersist.QueueQueries,
				kStore *recpersist.KioskCredentialStore,
				kQ *recpersist.KioskCredentialQueries,
				conStore *conpersist.ConsultationStore,
				privStore *conpersist.PrivacyStore,
				conQ *conpersist.ConsultationQueries,
			) error {
				if err := reccqrs.RegisterPatientHandlers(cmdBus, queryBus, patStore.Adapter(), patQ); err != nil {
					return err
				}
				if err := reccqrs.RegisterQueueHandlers(cmdBus, queryBus, qStore, qStore.Adapter(), qQ); err != nil {
					return err
				}
				if err := reccqrs.RegisterKioskCredentialHandlers(cmdBus, queryBus, kStore, kStore.Adapter(), kQ); err != nil {
					return err
				}
				return concqrs.RegisterConsultationHandlers(cmdBus, queryBus, conStore, conStore.Adapter(), privStore.Adapter(), conQ)
			},
		),
	)
}
