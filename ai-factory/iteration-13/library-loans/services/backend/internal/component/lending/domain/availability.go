package domain

import (
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CopyAvailability status values.
const (
	AvailabilityAvailable   = "available"
	AvailabilityUnavailable = "unavailable"
)

// CopyAvailability tracks whether a copy may be checked out locally within lending.
type CopyAvailability struct {
	CopyID        string
	Status        string
	Reason        string
	UpdatedAt     time.Time
	SourceVersion int64
	Exists        bool
}

type RegisterAvailableCopy struct {
	CopyID        string
	UpdatedAt     time.Time
	SourceVersion int64
}

type MarkCopyAvailable struct {
	CopyID        string
	UpdatedAt     time.Time
	SourceVersion int64
}

type MarkCopyUnavailable struct {
	CopyID        string
	Reason        string
	UpdatedAt     time.Time
	SourceVersion int64
}

func InitialCopyAvailability(id string) CopyAvailability {
	return CopyAvailability{CopyID: id}
}

func EvolveCopyAvailability(s CopyAvailability, ev any) CopyAvailability {
	switch e := ev.(type) {
	case events.CopyRegisteredAvailable:
		s.CopyID = e.CopyID
		s.Status = AvailabilityAvailable
		s.Reason = ""
		s.UpdatedAt = e.UpdatedAt
		s.Exists = true
	case events.CopyMarkedAvailable:
		s.CopyID = e.CopyID
		s.Status = AvailabilityAvailable
		s.Reason = ""
		s.UpdatedAt = e.UpdatedAt
		s.Exists = true
	case events.CopyMarkedUnavailable:
		s.CopyID = e.CopyID
		s.Status = AvailabilityUnavailable
		s.Reason = e.Reason
		s.UpdatedAt = e.UpdatedAt
		s.Exists = true
	}
	return s
}

func DecideRegisterAvailableCopy(s CopyAvailability, cmd RegisterAvailableCopy) ([]any, error) {
	if s.Exists {
		return nil, nil
	}
	return []any{events.CopyRegisteredAvailable{
		CopyID:    cmd.CopyID,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}

func DecideMarkCopyAvailable(s CopyAvailability, cmd MarkCopyAvailable) ([]any, error) {
	at := cmd.UpdatedAt.UTC()
	if s.Reason == "retired" || isStaleSync(s.Exists, s.SourceVersion, s.UpdatedAt, cmd.SourceVersion, at) {
		return nil, nil
	}
	return []any{events.CopyMarkedAvailable{
		CopyID:    cmd.CopyID,
		UpdatedAt: at,
	}}, nil
}

func DecideMarkCopyUnavailable(s CopyAvailability, cmd MarkCopyUnavailable) ([]any, error) {
	at := cmd.UpdatedAt.UTC()
	if s.Exists && s.Reason == "retired" {
		return nil, nil
	}
	if cmd.Reason != "retired" && isStaleSync(s.Exists, s.SourceVersion, s.UpdatedAt, cmd.SourceVersion, at) {
		return nil, nil
	}
	return []any{events.CopyMarkedUnavailable{
		CopyID:    cmd.CopyID,
		Reason:    cmd.Reason,
		UpdatedAt: at,
	}}, nil
}
