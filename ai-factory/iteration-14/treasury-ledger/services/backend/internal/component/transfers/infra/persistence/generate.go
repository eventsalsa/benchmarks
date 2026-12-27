package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom TransferInitiated.DestinationAccountNumber,TransferInitiated.DestinationRoutingNumber
