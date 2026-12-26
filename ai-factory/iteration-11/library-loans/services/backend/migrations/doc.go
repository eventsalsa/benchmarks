// Package migrations embeds global goose SQL migrations for all bounded contexts.
// Each bounded context uses its own distinct PostgreSQL schema.
package migrations

import "embed"

// FS holds all SQL migration files embedded at compile time.
//
//go:embed *.sql
var FS embed.FS
