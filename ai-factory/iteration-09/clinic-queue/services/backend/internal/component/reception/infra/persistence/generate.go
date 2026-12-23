package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.DateOfBirth,PatientRegistered.Email,PatientRegistered.Phone -upcast PatientCalled.v1->v2
