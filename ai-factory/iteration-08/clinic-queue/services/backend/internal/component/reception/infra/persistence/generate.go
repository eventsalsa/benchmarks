package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.ContactInfo,PatientContactUpdated.ContactInfo,PatientCheckedIn.DisplayName,PatientCheckedIn.Reason,PatientCalled.DisplayName,KioskTokenIssued.Token,KioskTokenRotated.Token
