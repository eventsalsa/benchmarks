// Package migrations embeds the SQL migrations for the transfers bounded context.
package migrations

import "embed"

// FS holds the goose SQL migration files for the transfers schema.
//
//go:embed *.sql
var FS embed.FS
