// Package migrations embeds lending SQL migrations for goose.
package migrations

import "embed"

// FS embeds SQL migrations for the lending schema.
//
//go:embed *.sql
var FS embed.FS
