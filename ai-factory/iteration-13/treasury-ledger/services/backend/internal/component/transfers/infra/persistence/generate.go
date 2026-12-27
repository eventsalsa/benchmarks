// Package persistence implements PostgreSQL event store, snapshot, encryption,
// and idempotency adapters for the transfers bounded context.
package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom TransferCreated.BeneficiaryAccountNumber,TransferCreated.BeneficiaryRoutingNumber -upcast TransferCreated.v1->v2
