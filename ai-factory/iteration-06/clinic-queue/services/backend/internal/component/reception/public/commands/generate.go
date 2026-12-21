package commands

//go:generate protoc -I /usr/include -I ../../../../../../../contracts/protos --go_out=../../../../.. --go_opt=module=clinicqueue reception/v1/commands.proto
