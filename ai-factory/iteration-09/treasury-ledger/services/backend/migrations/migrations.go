// Package migrations embeds the PostgreSQL schema migrations for the backend.
package migrations

import "embed"

// FS contains the ordered SQL migration files.
//
//go:embed *.sql
var FS embed.FS
