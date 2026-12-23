package bootstrap

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	consultationmigrations "clinicqueue.dev/backend/migrations/consultation"
	receptionmigrations "clinicqueue.dev/backend/migrations/reception"
)

func ApplyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	if err := applyEmbeddedMigrations(ctx, pool, receptionmigrations.FS, "reception"); err != nil {
		return err
	}
	if err := applyEmbeddedMigrations(ctx, pool, consultationmigrations.FS, "consultation"); err != nil {
		return err
	}
	return nil
}

func applyEmbeddedMigrations(ctx context.Context, pool *pgxpool.Pool, files embed.FS, label string) error {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return fmt.Errorf("read %s migrations: %w", label, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		content, err := files.ReadFile(entry.Name())
		if err != nil {
			return fmt.Errorf("read %s migration %s: %w", label, entry.Name(), err)
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin %s migration %s: %w", label, entry.Name(), err)
		}
		for _, statement := range splitSQLStatements(string(content)) {
			if _, err := tx.Exec(ctx, statement); err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("apply %s migration %s: %w", label, entry.Name(), err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit %s migration %s: %w", label, entry.Name(), err)
		}
	}
	return nil
}

func splitSQLStatements(sql string) []string {
	var builder strings.Builder
	for _, line := range strings.Split(sql, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		builder.WriteString(line)
		builder.WriteString("\n")
	}
	parts := strings.Split(builder.String(), ";")
	statements := make([]string, 0, len(parts))
	for _, part := range parts {
		statement := strings.TrimSpace(part)
		if statement != "" {
			statements = append(statements, statement)
		}
	}
	return statements
}
