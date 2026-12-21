// Package migrations embeds the lending PostgreSQL schema.
package migrations

import "embed"

//go:embed schema.sql
var schemaFS embed.FS

// SchemaSQL returns the full embedded schema migration SQL.
func SchemaSQL() string {
	data, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		panic(err)
	}
	return string(data)
}
