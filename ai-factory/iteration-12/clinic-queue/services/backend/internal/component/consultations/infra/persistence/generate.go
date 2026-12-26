// Package persistence owns consultations event store, snapshots, and encryption codecs.
package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom ConsultationNotesRecorded.Notes,ConsultationOutcomeRecorded.Summary
