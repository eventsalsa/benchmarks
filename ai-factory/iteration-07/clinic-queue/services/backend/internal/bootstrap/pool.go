package bootstrap

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/migrations"
)

// OpenPool parses the database URL and opens a sized pgx pool.
func OpenPool(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: parse database url: %w", err)
	}
	if cfg.PoolMaxConns > 0 {
		poolCfg.MaxConns = cfg.PoolMaxConns
	}
	if _, ok := poolCfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"]; !ok {
		poolCfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("bootstrap: ping database: %w", err)
	}
	return pool, nil
}

// ApplyMigrations applies all embedded schema migrations in lexical order.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	names, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		return fmt.Errorf("bootstrap: list migrations: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		content, readErr := migrations.FS.ReadFile(name)
		if readErr != nil {
			return fmt.Errorf("bootstrap: read migration %s: %w", name, readErr)
		}
		for _, statement := range splitSQLStatements(string(content)) {
			if _, execErr := pool.Exec(ctx, statement); execErr != nil {
				return fmt.Errorf("bootstrap: apply migration %s: %w", name, execErr)
			}
		}
	}
	return nil
}

func splitSQLStatements(sql string) []string {
	raw := strings.Split(sql, ";")
	statements := make([]string, 0, len(raw))
	for _, chunk := range raw {
		trimmed := strings.TrimSpace(chunk)
		if trimmed == "" || onlyComments(trimmed) {
			continue
		}
		statements = append(statements, trimmed)
	}
	return statements
}

func onlyComments(statement string) bool {
	for _, line := range strings.Split(statement, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "--") {
			return false
		}
	}
	return true
}
