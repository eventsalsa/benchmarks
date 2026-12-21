package public

//go:generate protoc -I ../../../../../../contracts/protos -I /usr/include --plugin=protoc-gen-go=../../../../scripts/protoc-gen-go --go_out=../../../.. --go_opt=module=github.com/eventsalsa/benchmarks/clinic-queue/services/backend consultation/v1/commands.proto consultation/v1/queries.proto
