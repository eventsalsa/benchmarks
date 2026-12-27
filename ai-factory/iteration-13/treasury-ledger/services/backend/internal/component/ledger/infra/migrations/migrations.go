// Package migrations embeds the SQL migrations for the ledger bounded context.
package migrations

import "embed"

// FS holds the goose SQL migration files for the ledger schema.
//
//go:embed *.sql
var FS embed.FS
