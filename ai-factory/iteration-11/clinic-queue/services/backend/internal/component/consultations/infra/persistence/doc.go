// Package persistence implements consultations Event-Sourced codecs and encryption helpers.
//
//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom ConsultationNotesRecorded.Notes
package persistence
