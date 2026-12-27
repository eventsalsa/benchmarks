package bootstrap

import (
	"fmt"
	"slices"

	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

// ValidSchemas lists all bounded-context PostgreSQL schemas owning DLQ tables.
var ValidSchemas = []string{"patrons", "catalog", "lending", "billing", "audit"}

// NewDLQStore returns a schema-qualified *dlqpostgres.DLQ for bc.
func NewDLQStore(bc string) (*dlqpostgres.DLQ, error) {
	if !slices.Contains(ValidSchemas, bc) {
		return nil, fmt.Errorf("unknown bounded context schema %q", bc)
	}
	return dlqpostgres.New(
		dlqpostgres.WithEntriesTable(bc+".dlq_entries"),
		dlqpostgres.WithArchiveTable(bc+".dlq_archive"),
	)
}
