// Package migrations embeds catalog SQL migrations for goose.
package migrations

import "embed"

// FS embeds SQL migrations for the catalog schema.
//
//go:embed *.sql
var FS embed.FS
