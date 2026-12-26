package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom TransferInitiated.BeneficiaryName,TransferInitiated.BeneficiaryAccountNumber,TransferInitiated.BeneficiaryRoutingNumber -upcast TransferSettled.v1->v2
