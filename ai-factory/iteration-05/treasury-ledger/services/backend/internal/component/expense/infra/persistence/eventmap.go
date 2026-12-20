package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -filename eventmap_gen.go
//go:generate go run ../../../../../cmd/eventmap-upcast -file eventmap_gen.go -event ExpenseApproved -from 1 -to 2 -patch-tests
