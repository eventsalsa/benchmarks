package main

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgermig "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/migrations"
	transfersmig "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/migrations"
	"github.com/example/treasury-ledger/services/backend/internal/config"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

type migrationSet struct {
	name   string
	schema string
	table  string
	files  fs.FS
}

func run(args []string) error {
	cmd := "up"
	if len(args) > 0 {
		cmd = args[0]
	}

	cfg, err := config.LoadMigrate()
	if err != nil {
		return err
	}
	logger := bootstrap.NewLogger(cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	db, err := sql.Open("pgx", cfg.AppMigratorDatabaseURL.Expose())
	if err != nil {
		return fmt.Errorf("open migrator db: %w", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping migrator db: %w", err)
	}

	sets := []migrationSet{
		{name: "transfers", schema: "transfers", table: "transfers.goose_db_version", files: transfersmig.Files},
		{name: "ledger", schema: "ledger", table: "ledger.goose_db_version", files: ledgermig.Files},
	}

	for _, s := range sets {
		if _, err := db.ExecContext(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s AUTHORIZATION app_migrator", s.schema)); err != nil {
			return fmt.Errorf("ensure schema %s: %w", s.schema, err)
		}
		provider, err := goose.NewProvider(goose.DialectPostgres, db, s.files, goose.WithTableName(s.table))
		if err != nil {
			return fmt.Errorf("goose provider %s: %w", s.name, err)
		}
		switch cmd {
		case "up":
			res, err := provider.Up(ctx)
			if err != nil {
				return fmt.Errorf("migrate up %s: %w", s.name, err)
			}
			logger.Info("migrations applied", "context", s.name, "count", len(res))
		case "status":
			st, err := provider.Status(ctx)
			if err != nil {
				return fmt.Errorf("migrate status %s: %w", s.name, err)
			}
			logger.Info("migration status", "context", s.name, "count", len(st))
		default:
			return fmt.Errorf("unsupported command %q (use up|status)", cmd)
		}
	}
	return nil
}
