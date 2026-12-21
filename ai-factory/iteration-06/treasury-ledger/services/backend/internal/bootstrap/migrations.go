package bootstrap

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/migrations"
)

// ApplyMigrations applies the embedded expenses and payouts schema DDL idempotently.
func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	loaders := []func() (string, error){
		migrations.ExpensesSQL,
		migrations.PayoutsSQL,
		migrations.CostCenterSQL,
	}
	for _, load := range loaders {
		script, err := load()
		if err != nil {
			return fmt.Errorf("bootstrap: load migration: %w", err)
		}
		for _, stmt := range splitStatements(script) {
			if _, err := pool.Exec(ctx, stmt); err != nil {
				return fmt.Errorf("bootstrap: apply migration statement: %w", err)
			}
		}
	}
	return nil
}

func splitStatements(script string) []string {
	parts := strings.Split(script, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		stmt := strings.TrimSpace(part)
		if stmt == "" || onlyComments(stmt) {
			continue
		}
		out = append(out, stmt)
	}
	return out
}

func onlyComments(stmt string) bool {
	for _, line := range strings.Split(stmt, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "--") {
			return false
		}
	}
	return true
}
