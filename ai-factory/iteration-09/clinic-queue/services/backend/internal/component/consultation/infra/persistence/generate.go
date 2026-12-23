package persistence

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events/v1 -output . -package persistence -custom ConsultationPatientRegistered.FullName,ConsultationPatientRegistered.DateOfBirth,ConsultationPatientRegistered.Email,ConsultationPatientRegistered.Phone,ConsultationRecorded.Notes,ConsultationRecorded.Diagnosis
