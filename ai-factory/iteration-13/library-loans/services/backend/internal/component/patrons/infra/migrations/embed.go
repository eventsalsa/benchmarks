// Package migrations embeds patrons SQL migrations for goose.
package migrations

import "embed"

// FS embeds SQL migrations for the patrons schema.
//
//go:embed *.sql
var FS embed.FS
