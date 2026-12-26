package transfersv2

//go:generate protoc -I ../../../../../../../../contracts/protos --go_out=. --go_opt=module=github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v2 transfers/v2/events.proto
