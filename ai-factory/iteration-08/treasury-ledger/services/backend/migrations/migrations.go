// Package migrations embeds the Treasury Ledger PostgreSQL schema migrations.
package migrations

import "embed"

// FS contains all SQL migration files for the treasury-ledger database.
//
//go:embed *.sql
var FS embed.FS
