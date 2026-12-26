// Package migrations embeds global goose SQL migrations for clinic-queue.
// Bounded contexts use distinct PostgreSQL schemas.
package migrations

import "embed"

// FS holds embedded SQL migration files.
//
//go:embed *.sql
var FS embed.FS
