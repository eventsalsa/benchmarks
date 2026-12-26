// Package migrations embeds global goose SQL migrations for clinic-queue.
// Distinct PostgreSQL schemas per bounded context are managed inside migration files.
package migrations

import "embed"

// FS holds embedded SQL migration files.
//
//go:embed *.sql
var FS embed.FS
