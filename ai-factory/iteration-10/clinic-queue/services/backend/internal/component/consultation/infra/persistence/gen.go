package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom ConsultationOpened.TriageReason,ConsultationRecorded.ClinicalNotes,ConsultationRecorded.DiagnosisSummary
