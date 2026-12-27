// Package migrations embeds billing SQL migrations for goose.
package migrations

import "embed"

// FS embeds SQL migrations for the billing schema.
//
//go:embed *.sql
var FS embed.FS
