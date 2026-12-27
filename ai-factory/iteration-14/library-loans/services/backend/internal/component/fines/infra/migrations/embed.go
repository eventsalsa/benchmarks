package migrations

import "embed"

// Files embeds SQL migrations for the fines bounded context.
//
//go:embed *.sql
var Files embed.FS
