package migrations

import "embed"

// Files holds the embedded goose SQL migrations for the ledger schema.
//
//go:embed *.sql
var Files embed.FS
