package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib" // register pgx database/sql driver for goose
	"github.com/pressly/goose/v3"

	auditmig "github.com/example/library-loans/services/backend/internal/component/audit/infra/migrations"
	billingmig "github.com/example/library-loans/services/backend/internal/component/billing/infra/migrations"
	catalogmig "github.com/example/library-loans/services/backend/internal/component/catalog/infra/migrations"
	lendingmig "github.com/example/library-loans/services/backend/internal/component/lending/infra/migrations"
	patronsmig "github.com/example/library-loans/services/backend/internal/component/patrons/infra/migrations"
)

type bcMigration struct {
	schema string
	fs     fs.FS
}

// RunMigrations applies all per-BC embedded goose migrations using app_migrator credentials.
func RunMigrations(ctx context.Context, migratorDSN string) error {
	db, err := sql.Open("pgx", migratorDSN)
	if err != nil {
		return fmt.Errorf("open migrator db: %w", err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping migrator db: %w", err)
	}

	bcs := []bcMigration{
		{schema: "patrons", fs: patronsmig.FS},
		{schema: "catalog", fs: catalogmig.FS},
		{schema: "lending", fs: lendingmig.FS},
		{schema: "billing", fs: billingmig.FS},
		{schema: "audit", fs: auditmig.FS},
	}

	for _, bc := range bcs {
		provider, err := goose.NewProvider(
			goose.DialectPostgres,
			db,
			bc.fs,
			goose.WithTableName(bc.schema+".goose_db_version"),
		)
		if err != nil {
			return fmt.Errorf("init goose provider (%s): %w", bc.schema, err)
		}
		if _, err := provider.Up(ctx); err != nil {
			return fmt.Errorf("apply migrations (%s): %w", bc.schema, err)
		}
	}
	return nil
}
