package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -upcast QueueEntryCalled.v1->v2,QueueEntryCompleted.v1->v2 -custom PatientRegistered.FullName,PatientRegistered.Email,PatientRegistered.Phone,PatientRegistered.DateOfBirth
