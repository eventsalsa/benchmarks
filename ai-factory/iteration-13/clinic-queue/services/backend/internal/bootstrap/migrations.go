package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	conmigrations "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/migrations"
	recmigrations "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/migrations"
)

// RunMigrations applies embedded per-BC goose SQL migrations using the app_migrator DSN.
func RunMigrations(ctx context.Context, migratorDSN string) error {
	cfg, err := pgx.ParseConfig(migratorDSN)
	if err != nil {
		return fmt.Errorf("parse migrator DSN: %w", err)
	}
	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping migrator db: %w", err)
	}

	// Ensure schemas exist before goose creates per-schema version tables.
	for _, stmt := range []string{
		`CREATE SCHEMA IF NOT EXISTS reception AUTHORIZATION app_migrator`,
		`CREATE SCHEMA IF NOT EXISTS consultations AUTHORIZATION app_migrator`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("ensure schema: %w", err)
		}
	}

	recStore, err := database.NewStore(database.DialectPostgres, "reception.goose_db_version")
	if err != nil {
		return fmt.Errorf("init reception goose store: %w", err)
	}
	recProvider, err := goose.NewProvider("", db, recmigrations.FS, goose.WithStore(recStore))
	if err != nil {
		return fmt.Errorf("init reception goose provider: %w", err)
	}
	if _, err := recProvider.Up(ctx); err != nil {
		return fmt.Errorf("migrate reception: %w", err)
	}

	conStore, err := database.NewStore(database.DialectPostgres, "consultations.goose_db_version")
	if err != nil {
		return fmt.Errorf("init consultations goose store: %w", err)
	}
	conProvider, err := goose.NewProvider("", db, conmigrations.FS, goose.WithStore(conStore))
	if err != nil {
		return fmt.Errorf("init consultations goose provider: %w", err)
	}
	if _, err := conProvider.Up(ctx); err != nil {
		return fmt.Errorf("migrate consultations: %w", err)
	}

	return nil
}
