package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events/v1 -output . -package persistence -custom TransferCreated.SourceAccountHolder,TransferCreated.SourceAccountNumber,TransferCreated.SourceBankCode,TransferCreated.DestinationAccountHolder,TransferCreated.DestinationAccountNumber,TransferCreated.DestinationBankCode
