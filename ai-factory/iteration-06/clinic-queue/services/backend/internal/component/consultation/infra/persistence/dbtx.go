// Package persistence implements consultation event-sourced persistence,
// encryption field codecs, snapshots, and encrypted consultation read helpers.
package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DBTX is the explicit query/exec contract shared by pgx.Tx and *pgxpool.Pool.
// Transactions are always passed explicitly by callers; never resolved from context.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}
