// Package migrations embeds audit SQL migrations for goose.
package migrations

import "embed"

// FS embeds SQL migrations for the audit schema.
//
//go:embed *.sql
var FS embed.FS
