// Package persistence implements reception Event-Sourced codecs, encryption helpers, and snapshot codecs.
//
//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.Email,PatientRegistered.Phone,PatientRegistered.DateOfBirth,PatientCheckedIn.ReasonForVisit
package persistence
