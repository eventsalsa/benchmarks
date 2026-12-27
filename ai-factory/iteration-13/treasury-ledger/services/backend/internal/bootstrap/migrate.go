package bootstrap

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // register pgx database/sql driver for goose
	"github.com/pressly/goose/v3"

	ledgermigrations "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/migrations"
	transfersmigrations "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/migrations"
)

// RunMigrations applies embedded per-BC goose SQL migrations sequentially using
// the dedicated app_migrator connection string.
func RunMigrations(ctx context.Context, migratorDSN string) error {
	db, err := sql.Open("pgx", migratorDSN)
	if err != nil {
		return fmt.Errorf("open migrator db: %w", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping migrator db: %w", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}

	// Transfers migrations (version table inside migrator schema).
	goose.SetTableName("migrator.goose_transfers_version")
	goose.SetBaseFS(transfersmigrations.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		return fmt.Errorf("apply transfers migrations: %w", err)
	}

	// Ledger migrations (version table inside migrator schema).
	goose.SetTableName("migrator.goose_ledger_version")
	goose.SetBaseFS(ledgermigrations.FS)
	if err := goose.UpContext(ctx, db, "."); err != nil {
		return fmt.Errorf("apply ledger migrations: %w", err)
	}
	return nil
}
