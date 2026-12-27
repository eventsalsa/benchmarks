package migrations

import "embed"

// FS embeds consultations's versioned goose SQL migrations.
//
//go:embed *.sql
var FS embed.FS
