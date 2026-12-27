package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -upcast ConsultationOpened.v1->v2,ConsultationCompleted.v1->v2 -custom PatientProfileRecorded.FullName,PatientProfileRecorded.DateOfBirth,ConsultationNotesRecorded.ClinicalNotes,ConsultationNotesRecorded.OutcomeSummary,ConsultationCompleted.v2.ReferralNotes
