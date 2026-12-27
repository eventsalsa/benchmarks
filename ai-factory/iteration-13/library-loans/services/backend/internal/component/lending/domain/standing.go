package domain

import (
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// PatronStanding status values.
const (
	StandingActive    = "active"
	StandingSuspended = "suspended"
	StandingClosed    = "closed"
)

// PatronStanding tracks a patron's borrowing eligibility locally within lending.
type PatronStanding struct {
	PatronID      string
	Status        string
	UpdatedAt     time.Time
	SourceVersion int64
	Exists        bool
}

type RegisterPatronStanding struct {
	PatronID      string
	RegisteredAt  time.Time
	SourceVersion int64
}

type SuspendPatronStanding struct {
	PatronID      string
	SuspendedAt   time.Time
	SourceVersion int64
}

type ReinstatePatronStanding struct {
	PatronID      string
	ReinstatedAt  time.Time
	SourceVersion int64
}

type ClosePatronStanding struct {
	PatronID      string
	ClosedAt      time.Time
	SourceVersion int64
}

func isStaleSync(exists bool, existingVer int64, existingAt time.Time, incomingVer int64, incomingAt time.Time) bool {
	if !exists {
		return false
	}
	if incomingVer > 0 && existingVer > 0 {
		return incomingVer <= existingVer
	}
	return !incomingAt.After(existingAt)
}

func InitialPatronStanding(id string) PatronStanding {
	return PatronStanding{PatronID: id}
}

func EvolvePatronStanding(s PatronStanding, ev any) PatronStanding {
	switch e := ev.(type) {
	case events.PatronStandingRegistered:
		s.PatronID = e.PatronID
		s.Status = StandingActive
		s.UpdatedAt = e.RegisteredAt
		s.Exists = true
	case events.PatronStandingSuspended:
		s.PatronID = e.PatronID
		s.Status = StandingSuspended
		s.UpdatedAt = e.SuspendedAt
		s.Exists = true
	case events.PatronStandingReinstated:
		s.PatronID = e.PatronID
		s.Status = StandingActive
		s.UpdatedAt = e.ReinstatedAt
		s.Exists = true
	case events.PatronStandingClosed:
		s.PatronID = e.PatronID
		s.Status = StandingClosed
		s.UpdatedAt = e.ClosedAt
		s.Exists = true
	}
	return s
}

func DecideRegisterPatronStanding(s PatronStanding, cmd RegisterPatronStanding) ([]any, error) {
	at := cmd.RegisteredAt.UTC()
	if s.Status == StandingClosed || isStaleSync(s.Exists, s.SourceVersion, s.UpdatedAt, cmd.SourceVersion, at) {
		return nil, nil
	}
	return []any{events.PatronStandingRegistered{
		PatronID:     cmd.PatronID,
		RegisteredAt: at,
	}}, nil
}

func DecideSuspendPatronStanding(s PatronStanding, cmd SuspendPatronStanding) ([]any, error) {
	at := cmd.SuspendedAt.UTC()
	if s.Status == StandingClosed || isStaleSync(s.Exists, s.SourceVersion, s.UpdatedAt, cmd.SourceVersion, at) {
		return nil, nil
	}
	return []any{events.PatronStandingSuspended{
		PatronID:    cmd.PatronID,
		SuspendedAt: at,
	}}, nil
}

func DecideReinstatePatronStanding(s PatronStanding, cmd ReinstatePatronStanding) ([]any, error) {
	at := cmd.ReinstatedAt.UTC()
	if s.Status == StandingClosed || isStaleSync(s.Exists, s.SourceVersion, s.UpdatedAt, cmd.SourceVersion, at) {
		return nil, nil
	}
	return []any{events.PatronStandingReinstated{
		PatronID:     cmd.PatronID,
		ReinstatedAt: at,
	}}, nil
}

func DecideClosePatronStanding(s PatronStanding, cmd ClosePatronStanding) ([]any, error) {
	if s.Status == StandingClosed {
		return nil, nil
	}
	return []any{events.PatronStandingClosed{
		PatronID: cmd.PatronID,
		ClosedAt: cmd.ClosedAt.UTC(),
	}}, nil
}
