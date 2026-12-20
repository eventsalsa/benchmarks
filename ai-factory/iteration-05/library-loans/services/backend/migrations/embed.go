package migrations

import "embed"

// Files embeds the SQL migrations executed at startup and in integration tests.
//
//go:embed 000001_init_lending.sql
var Files embed.FS

const InitLendingFile = "000001_init_lending.sql"
