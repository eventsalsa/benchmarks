package bootstrap

import (
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"

	lendingcqrs "library-loans/internal/lending/infra/cqrs"
	"library-loans/internal/lending/infra/messaging"
	lendingpg "library-loans/internal/lending/infra/persistence"
	"library-loans/internal/lending/infra/projections"
)

type LendingApp struct {
	CommandBus *command.Bus
	QueryBus   *query.Bus
	Crypto     *Crypto
	Pool       *pgxpool.Pool
}

func BuildLendingApp(pool *pgxpool.Pool, crypto *Crypto, logger watermill.LoggerAdapter, extraCmdMW ...command.Middleware) (*LendingApp, error) {
	cmdBus, queryBus, err := NewBuses(extraCmdMW...)
	if err != nil {
		return nil, err
	}
	outbox := messaging.NewSQLOutboxWriter(logger)
	repos := lendingcqrs.Repos{
		Patrons:      lendingpg.NewPatronRepository(pool, crypto.KeyStore, crypto.Envelope, crypto.Hasher, crypto.Keyring.Invalidate),
		Copies:       lendingpg.NewCopyRepository(pool),
		Loans:        lendingpg.NewLoanRepository(pool, outbox),
		LateFees:     lendingpg.NewLateFeeRepository(pool, outbox),
		AuditEntries: lendingpg.NewAuditEntryRepository(pool),
	}
	if err := lendingcqrs.RegisterCommands(cmdBus, repos); err != nil {
		return nil, fmt.Errorf("register commands: %w", err)
	}
	reader := projections.NewReader(pool, crypto.KeyStore, crypto.Envelope, crypto.Hasher)
	if err := reader.Register(queryBus); err != nil {
		return nil, fmt.Errorf("register queries: %w", err)
	}
	return &LendingApp{
		CommandBus: cmdBus,
		QueryBus:   queryBus,
		Crypto:     crypto,
		Pool:       pool,
	}, nil
}
