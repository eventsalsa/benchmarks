package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom TransferInitiated.v1.DestinationAccountNumber,TransferInitiated.v1.DestinationRoutingNumber,TransferInitiated.v2.DestinationAccountNumber,TransferInitiated.v2.DestinationRoutingNumber -upcast TransferInitiated.v1->v2
