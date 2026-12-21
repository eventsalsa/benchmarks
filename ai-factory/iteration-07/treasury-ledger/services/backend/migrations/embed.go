// Package migrations embeds the SQL migrations for the treasury-ledger backend.
package migrations

import "embed"

// FS contains all embedded SQL migration files.
//
//go:embed *.sql
var FS embed.FS
