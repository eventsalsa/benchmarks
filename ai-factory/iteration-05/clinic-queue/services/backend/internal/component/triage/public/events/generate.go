package events

//go:generate protoc -I ../../../../../../../contracts/protos --go_out=../../../../.. --go_opt=module=github.com/eventsalsa/clinic-queue/services/backend ../../../../../../../contracts/protos/triage/v1/events.proto
