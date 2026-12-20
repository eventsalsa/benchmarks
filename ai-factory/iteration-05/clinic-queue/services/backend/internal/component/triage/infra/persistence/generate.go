package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -filename eventmap_gen.go -custom PatientCheckedIn.ContactPhone
