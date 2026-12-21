// Package migrations embeds the SQL schema migrations for the clinic-queue monolith.
package migrations

import "embed"

// FS contains every numbered SQL migration applied in filename order.
//
//go:embed *.sql
var FS embed.FS
