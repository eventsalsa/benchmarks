// Package persistence implements PostgreSQL event store, snapshot, encryption,
// and blind-index adapters for the ledger bounded context.
package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom AccountOpened.AccountNumber,AccountOpened.RoutingNumber
