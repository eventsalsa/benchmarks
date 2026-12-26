package transfersv1

//go:generate protoc -I ../../../../../../../../contracts/protos --go_out=. --go_opt=module=github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v1 transfers/v1/events.proto
