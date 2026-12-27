package migrations

import "embed"

// FS embeds reception's versioned goose SQL migrations.
//
//go:embed *.sql
var FS embed.FS
