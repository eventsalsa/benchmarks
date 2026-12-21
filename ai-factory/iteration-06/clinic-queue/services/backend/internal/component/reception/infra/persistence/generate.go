package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.Email,PatientRegistered.Phone,KioskTokenIssued.TokenSecret
