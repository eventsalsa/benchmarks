package bootstrap

import (
	"context"
	"log/slog"
	"net/http"

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgercmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transferscmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

// NamedRolePools separates per-BC RoleScopedPools cleanly without fx.Private.
type NamedRolePools struct {
	TransfersRW *schemaiso.RoleScopedPool
	TransfersRO *schemaiso.RoleScopedPool
	LedgerRW    *schemaiso.RoleScopedPool
	LedgerRO    *schemaiso.RoleScopedPool
}

// NamedStores exposes both concrete *storepostgres.Store and decoratable store.EventStore.
type NamedStores struct {
	TransfersRaw   *storepostgres.Store
	TransfersStore store.EventStore
	LedgerRaw      *storepostgres.Store
	LedgerStore    store.EventStore
}

// ServerModule wires the HTTP API process without sealing test-decoratable seams.
var ServerModule = fx.Options(
	fx.Provide(
		config.LoadServer,
		func(cfg *config.ServerConfig) *slog.Logger {
			return NewLogger(cfg.LogLevel)
		},
		newServerRolePools,
		newNamedStores,
		func(cfg *config.ServerConfig) (*transferspersist.EncryptionBundle, error) {
			return transferspersist.NewEncryptionBundle(cfg.EncryptionKEKID, cfg.EncryptionKeys)
		},
		newServerCommandBus,
		newServerQueryBus,
		newTransfersRuntime,
		newLedgerRuntime,
		func(cfg *config.ServerConfig) (openapi.SecurityHandler, error) {
			return delivery.NewJWTSecurityHandler(cfg.AuthJWTPublicKey)
		},
		func(cmdBus *command.Bus, queryBus *query.Bus, logger *slog.Logger) (openapi.Handler, error) {
			return delivery.NewHandler(cmdBus, queryBus, logger)
		},
		func(cfg *config.ServerConfig, cmdBus *command.Bus, logger *slog.Logger) (*delivery.SettlementWebhookHandler, error) {
			return delivery.NewSettlementWebhookHandler(cfg.PaymentWebhookSecret.Expose(), cmdBus, logger)
		},
		delivery.NewMux,
	),
	fx.Invoke(registerServerHandlers),
)

func newServerRolePools(lc fx.Lifecycle, cfg *config.ServerConfig) (*NamedRolePools, error) {
	ctx := context.Background()
	rwPool, err := NewPool(ctx, cfg.AppRWDatabaseURL.Expose(), cfg.APIPoolMaxConns, cfg.IdleInTxTimeout)
	if err != nil {
		return nil, err
	}
	roPool, err := NewPool(ctx, cfg.AppRODatabaseURL.Expose(), cfg.APIPoolMaxConns, cfg.IdleInTxTimeout)
	if err != nil {
		rwPool.Close()
		return nil, err
	}

	transfersRW, err := schemaiso.NewRoleScopedPool(rwPool, "transfers_rw")
	if err != nil {
		rwPool.Close()
		roPool.Close()
		return nil, err
	}
	transfersRO, err := schemaiso.NewRoleScopedPool(roPool, "transfers_ro")
	if err != nil {
		rwPool.Close()
		roPool.Close()
		return nil, err
	}
	ledgerRW, err := schemaiso.NewRoleScopedPool(rwPool, "ledger_rw")
	if err != nil {
		rwPool.Close()
		roPool.Close()
		return nil, err
	}
	ledgerRO, err := schemaiso.NewRoleScopedPool(roPool, "ledger_ro")
	if err != nil {
		rwPool.Close()
		roPool.Close()
		return nil, err
	}

	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			rwPool.Close()
			roPool.Close()
			return nil
		},
	})
	return &NamedRolePools{
		TransfersRW: transfersRW,
		TransfersRO: transfersRO,
		LedgerRW:    ledgerRW,
		LedgerRO:    ledgerRO,
	}, nil
}

func newNamedStores() *NamedStores {
	tRaw := transferspersist.NewEventStore()
	lRaw := ledgerpersist.NewEventStore()
	return &NamedStores{
		TransfersRaw:   tRaw,
		TransfersStore: tRaw,
		LedgerRaw:      lRaw,
		LedgerStore:    lRaw,
	}
}

func newServerCommandBus(p CommandMiddlewareParams) (*command.Bus, error) {
	return NewCommandBus(p.Inner...)
}

func newServerQueryBus() (*query.Bus, error) {
	return NewQueryBus()
}

func newTransfersRuntime(
	cfg *config.ServerConfig,
	pools *NamedRolePools,
	stores *NamedStores,
	enc *transferspersist.EncryptionBundle,
) (*transferscqrs.TransferRuntime, error) {
	snapStore, err := transferspersist.NewSnapshotStore()
	if err != nil {
		return nil, err
	}
	codec, err := transferspersist.NewTransferEventCodec(enc.Envelope, enc.KeyStore)
	if err != nil {
		return nil, err
	}
	summaryProj, err := transfersproj.NewTransferSummariesProjection(codec)
	if err != nil {
		return nil, err
	}
	return transferscqrs.NewTransferRuntime(transferscqrs.Dependencies{
		RWDB:           pools.TransfersRW,
		RODB:           pools.TransfersRO,
		EventStore:     stores.TransfersStore,
		SnapshotStore:  snapStore,
		Codec:          codec,
		Projections:    []cqrspostgres.Projection{summaryProj},
		KeyStore:       enc.KeyStore,
		Envelope:       enc.Envelope,
		CachingKeyring: enc.CachingKeyring,
		SnapshotEvery:  cfg.TransferSnapshotEvery,
	})
}

func newLedgerRuntime(
	cfg *config.ServerConfig,
	pools *NamedRolePools,
	stores *NamedStores,
) (*ledgercqrs.LedgerRuntime, error) {
	snapStore, err := ledgerpersist.NewSnapshotStore()
	if err != nil {
		return nil, err
	}
	codec, err := ledgerpersist.NewEventCodec()
	if err != nil {
		return nil, err
	}
	balProj, err := ledgerproj.NewAccountBalancesProjection()
	if err != nil {
		return nil, err
	}
	entryProj, err := ledgerproj.NewLedgerEntriesProjection()
	if err != nil {
		return nil, err
	}
	return ledgercqrs.NewLedgerRuntime(ledgercqrs.Dependencies{
		RWDB:                    pools.LedgerRW,
		RODB:                    pools.LedgerRO,
		EventStore:              stores.LedgerStore,
		StreamReader:            stores.LedgerRaw,
		SnapshotStore:           snapStore,
		Codec:                   codec,
		AccountProjections:      []cqrspostgres.Projection{balProj},
		JournalEntryProjections: []cqrspostgres.Projection{balProj, entryProj},
		AccountSnapshotEvery:    cfg.AccountSnapshotEvery,
		EntrySnapshotEvery:      cfg.EntrySnapshotEvery,
	})
}

func registerServerHandlers(
	cfg *config.ServerConfig,
	cmdBus *command.Bus,
	queryBus *query.Bus,
	tRT *transferscqrs.TransferRuntime,
	lRT *ledgercqrs.LedgerRuntime,
	_ *http.ServeMux,
) error {
	// Transfers commands.
	initH := transferscqrs.NewInitiateTransferHandler(tRT, cfg.TransferApprovalThresholdMinor)
	if err := command.Register[*transferscmdsv1.InitiateTransfer](cmdBus, initH); err != nil {
		return err
	}
	approveH, err := transferscqrs.NewApproveTransferHandler(tRT)
	if err != nil {
		return err
	}
	if err := command.Register[*transferscmdsv1.ApproveTransfer](cmdBus, approveH); err != nil {
		return err
	}
	rejectH, err := transferscqrs.NewRejectTransferHandler(tRT)
	if err != nil {
		return err
	}
	if err := command.Register[*transferscmdsv1.RejectTransfer](cmdBus, rejectH); err != nil {
		return err
	}
	reverseH, err := transferscqrs.NewReverseTransferHandler(tRT)
	if err != nil {
		return err
	}
	if err := command.Register[*transferscmdsv1.ReverseTransfer](cmdBus, reverseH); err != nil {
		return err
	}
	cbH, err := transferscqrs.NewRecordSettlementCallbackHandler(tRT)
	if err != nil {
		return err
	}
	if err := command.Register[*transferscmdsv1.RecordSettlementCallback](cmdBus, cbH); err != nil {
		return err
	}
	cancelH, err := transferscqrs.NewCancelTransferHandler(tRT)
	if err != nil {
		return err
	}
	if err := command.Register[*transferscmdsv1.CancelTransfer](cmdBus, cancelH); err != nil {
		return err
	}
	eraseH := transferscqrs.NewEraseBankDetailsHandler(tRT)
	if err := command.Register[*transferscmdsv1.EraseBankDetails](cmdBus, eraseH); err != nil {
		return err
	}

	// Transfers queries.
	if err := query.Register[*transfersqueriesv1.GetTransfer, *transfersqueriesv1.TransferSummary](queryBus, transferscqrs.NewGetTransferHandler(tRT.RODB)); err != nil {
		return err
	}
	if err := query.Register[*transfersqueriesv1.ListTransfers, *transfersqueriesv1.ListTransfersResponse](queryBus, transferscqrs.NewListTransfersHandler(tRT.RODB)); err != nil {
		return err
	}

	// Ledger commands.
	openH, err := ledgercqrs.NewOpenAccountHandler(lRT)
	if err != nil {
		return err
	}
	if err := command.Register[*ledgercmdsv1.OpenAccount](cmdBus, openH); err != nil {
		return err
	}
	closeH := ledgercqrs.NewCloseAccountHandler(lRT)
	if err := command.Register[*ledgercmdsv1.CloseAccount](cmdBus, closeH); err != nil {
		return err
	}
	postH := ledgercqrs.NewPostJournalEntryHandler(lRT)
	if err := command.Register[*ledgercmdsv1.PostJournalEntry](cmdBus, postH); err != nil {
		return err
	}

	// Ledger queries.
	if err := query.Register[*ledgerqueriesv1.GetAccount, *ledgerqueriesv1.AccountBalance](queryBus, ledgercqrs.NewGetAccountHandler(lRT.RODB)); err != nil {
		return err
	}
	if err := query.Register[*ledgerqueriesv1.ListAccounts, *ledgerqueriesv1.ListAccountsResponse](queryBus, ledgercqrs.NewListAccountsHandler(lRT.RODB)); err != nil {
		return err
	}
	if err := query.Register[*ledgerqueriesv1.GetJournalEntry, *ledgerqueriesv1.JournalEntrySummary](queryBus, ledgercqrs.NewGetJournalEntryHandler(lRT.RODB)); err != nil {
		return err
	}
	if err := query.Register[*ledgerqueriesv1.ListJournalEntries, *ledgerqueriesv1.ListJournalEntriesResponse](queryBus, ledgercqrs.NewListJournalEntriesHandler(lRT.RODB)); err != nil {
		return err
	}
	return nil
}
