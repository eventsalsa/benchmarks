package bootstrap

import (
	"context"
	"fmt"

	"example.com/library-lending/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationLockKey = "lending_schema_migrations"

// RunMigrations applies all embedded SQL migrations under a PostgreSQL advisory lock.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	names, err := migrations.Files()
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(hashtext($1))", migrationLockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext($1))", migrationLockKey)
	}()
	for _, name := range names {
		content, readErr := migrations.FS.ReadFile(name)
		if readErr != nil {
			return fmt.Errorf("read migration %s: %w", name, readErr)
		}
		if _, execErr := conn.Conn().PgConn().Exec(ctx, string(content)).ReadAll(); execErr != nil {
			return fmt.Errorf("apply migration %s: %w", name, execErr)
		}
	}
	return nil
}
