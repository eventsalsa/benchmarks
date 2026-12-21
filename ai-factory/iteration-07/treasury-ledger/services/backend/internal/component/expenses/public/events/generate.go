package events

//go:generate protoc -I ../../../../../../../contracts/protos --go_out=../../../../.. --go_opt=module=github.com/eventsalsa/benchmarks/treasury-ledger/services/backend expenses/v1/events.proto expenses/v2/expense_approved_v2.proto
