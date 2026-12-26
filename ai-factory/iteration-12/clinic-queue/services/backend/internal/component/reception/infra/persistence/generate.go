// Package persistence owns reception event store, snapshots, encryption codecs, and schema constants.
package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.Email,PatientRegistered.Phone -upcast PatientCheckedIn.v1->v2
