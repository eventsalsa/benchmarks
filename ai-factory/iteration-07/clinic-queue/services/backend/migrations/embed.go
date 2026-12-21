// Package migrations embeds the SQL schema migrations for the clinic queue backend.
package migrations

import "embed"

// FS embeds all schema migration files in lexical order.
//
//go:embed *.sql
var FS embed.FS
