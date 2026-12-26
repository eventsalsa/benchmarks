package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v2"
)

func TestPatient(t *testing.T) {
	pid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	registered := v1.PatientRegistered{
		PatientID:    pid,
		FullName:     "Alice Doe",
		Email:        "alice@example.com",
		Phone:        "+33102030405",
		DateOfBirth:  "1990-01-15",
		RegisteredAt: now,
	}

	t.Run("register happy path", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			When(pid.String(), domain.RegisterPatientCommand{
				PatientID:    pid,
				FullName:     " Alice Doe ",
				Email:        " ALICE@Example.COM ",
				Phone:        "+33102030405",
				DateOfBirth:  "1990-01-15",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			Then(registered)
	})

	for _, tc := range []struct {
		name string
		cmd  domain.RegisterPatientCommand
	}{
		{"nil patient id", domain.RegisterPatientCommand{FullName: "A", Email: "a@b.c", Phone: "1", DateOfBirth: "1990-01-01"}},
		{"empty full name", domain.RegisterPatientCommand{PatientID: pid, FullName: "   ", Email: "a@b.c", Phone: "1", DateOfBirth: "1990-01-01"}},
		{"invalid email no at", domain.RegisterPatientCommand{PatientID: pid, FullName: "A", Email: "invalid", Phone: "1", DateOfBirth: "1990-01-01"}},
		{"degenerate email at only", domain.RegisterPatientCommand{PatientID: pid, FullName: "A", Email: "@", Phone: "1", DateOfBirth: "1990-01-01"}},
		{"empty phone", domain.RegisterPatientCommand{PatientID: pid, FullName: "A", Email: "a@b.c", Phone: " ", DateOfBirth: "1990-01-01"}},
		{"empty dob", domain.RegisterPatientCommand{PatientID: pid, FullName: "A", Email: "a@b.c", Phone: "1", DateOfBirth: ""}},
	} {
		t.Run("register invalid "+tc.name, func(t *testing.T) {
			spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
				When(pid.String(), tc.cmd, domain.DecideRegisterPatient).
				ThenErrorIs(domain.ErrInvalidPatientDetails)
		})
	}

	t.Run("register duplicate", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			Given(registered).
			When(pid.String(), domain.RegisterPatientCommand{
				PatientID: pid, FullName: "Alice Doe", Email: "alice@example.com",
				Phone: "+33102030405", DateOfBirth: "1990-01-15", RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrPatientAlreadyExists)
	})

	t.Run("register after erasure rejected", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			Given(registered, v1.PatientErased{PatientID: pid, Reason: "gdpr", ErasedAt: now}).
			When(pid.String(), domain.RegisterPatientCommand{
				PatientID: pid, FullName: "Alice Doe", Email: "alice@example.com",
				Phone: "+33102030405", DateOfBirth: "1990-01-15", RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrPatientErased)
	})

	t.Run("erase unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			When(pid.String(), domain.ErasePatientCommand{PatientID: pid, Reason: "gdpr", ErasedAt: now}, domain.DecideErasePatient).
			ThenErrorIs(domain.ErrPatientNotFound)
	})

	t.Run("erase happy path", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			Given(registered).
			When(pid.String(), domain.ErasePatientCommand{PatientID: pid, Reason: "gdpr", ErasedAt: now}, domain.DecideErasePatient).
			Then(v1.PatientErased{PatientID: pid, Reason: "gdpr", ErasedAt: now})
	})

	t.Run("erase idempotent noop", func(t *testing.T) {
		spectest.For(t, domain.PatientInitial, domain.PatientEvolve).
			Given(registered, v1.PatientErased{PatientID: pid, Reason: "gdpr", ErasedAt: now}).
			When(pid.String(), domain.ErasePatientCommand{PatientID: pid, Reason: "gdpr", ErasedAt: now}, domain.DecideErasePatient).
			Then()
	})
}

func TestQueueEntry(t *testing.T) {
	eid := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	pid := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	cid := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	now := time.Date(2026, 12, 26, 10, 5, 0, 0, time.UTC)

	checkedIn := v1.PatientCheckedIn{EntryID: eid, PatientID: pid, QueueNumber: "A01", TriageReason: "Fever", Priority: "urgent", CheckedInAt: now}
	called := v2.PatientCalled{EntryID: eid, PatientID: pid, Room: "Room 1", TriageReason: "Fever", Priority: "urgent", CalledAt: now}
	cancelled := v1.QueueEntryCancelled{EntryID: eid, PatientID: pid, Reason: "left clinic", CancelledAt: now}
	noShow := v1.PatientMarkedNoShow{EntryID: eid, PatientID: pid, MarkedAt: now}
	completed := v1.QueueEntryCompleted{EntryID: eid, PatientID: pid, ConsultationID: cid, CompletedAt: now}

	t.Run("check in happy path", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			When(eid.String(), domain.CheckInPatientCommand{
				EntryID: eid, PatientID: pid, QueueNumber: "A01", TriageReason: "Fever", Priority: "urgent", CheckedInAt: now,
			}, domain.DecideCheckInPatient).
			Then(checkedIn)
	})

	for _, tc := range []struct {
		name string
		cmd  domain.CheckInPatientCommand
	}{
		{"nil patient", domain.CheckInPatientCommand{EntryID: eid, QueueNumber: "A01", TriageReason: "Fever", Priority: "normal"}},
		{"empty queue number", domain.CheckInPatientCommand{EntryID: eid, PatientID: pid, QueueNumber: " ", TriageReason: "Fever", Priority: "normal"}},
		{"empty triage", domain.CheckInPatientCommand{EntryID: eid, PatientID: pid, QueueNumber: "A01", TriageReason: "", Priority: "normal"}},
		{"invalid priority", domain.CheckInPatientCommand{EntryID: eid, PatientID: pid, QueueNumber: "A01", TriageReason: "Fever", Priority: "critical"}},
	} {
		t.Run("check in invalid "+tc.name, func(t *testing.T) {
			spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
				When(eid.String(), tc.cmd, domain.DecideCheckInPatient).
				ThenErrorIs(domain.ErrInvalidQueueEntry)
		})
	}

	t.Run("check in duplicate rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn).
			When(eid.String(), domain.CheckInPatientCommand{
				EntryID: eid, PatientID: pid, QueueNumber: "A01", TriageReason: "Fever", Priority: "urgent", CheckedInAt: now,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrEntryAlreadyCheckedIn)
	})

	t.Run("call waiting patient", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn).
			When(eid.String(), domain.CallPatientCommand{EntryID: eid, Room: "Room 1", CalledAt: now}, domain.DecideCallPatient).
			Then(called)
	})

	t.Run("call unknown entry rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			When(eid.String(), domain.CallPatientCommand{EntryID: eid, Room: "Room 1", CalledAt: now}, domain.DecideCallPatient).
			ThenErrorIs(domain.ErrEntryNotFound)
	})

	t.Run("call empty room rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn).
			When(eid.String(), domain.CallPatientCommand{EntryID: eid, Room: "  ", CalledAt: now}, domain.DecideCallPatient).
			ThenErrorIs(domain.ErrInvalidRoom)
	})

	t.Run("call already called rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, called).
			When(eid.String(), domain.CallPatientCommand{EntryID: eid, Room: "Room 2", CalledAt: now}, domain.DecideCallPatient).
			ThenErrorIs(domain.ErrInvalidStateTransition)
	})

	t.Run("historical v1 PatientCalled evolves queue entry to called", func(t *testing.T) {
		v1Called := v1.PatientCalled{EntryID: eid, PatientID: pid, Room: "Legacy 1", TriageReason: "Fever", CalledAt: now}
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, v1Called).
			When(eid.String(), domain.MarkNoShowCommand{EntryID: eid, MarkedAt: now}, domain.DecideMarkNoShow).
			Then(noShow)
	})

	t.Run("cancel waiting patient", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn).
			When(eid.String(), domain.CancelQueueEntryCommand{EntryID: eid, Reason: "left clinic", CancelledAt: now}, domain.DecideCancelQueueEntry).
			Then(cancelled)
	})

	t.Run("cancel called patient", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, called).
			When(eid.String(), domain.CancelQueueEntryCommand{EntryID: eid, Reason: "left clinic", CancelledAt: now}, domain.DecideCancelQueueEntry).
			Then(cancelled)
	})

	t.Run("cancel unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			When(eid.String(), domain.CancelQueueEntryCommand{EntryID: eid, Reason: "x", CancelledAt: now}, domain.DecideCancelQueueEntry).
			ThenErrorIs(domain.ErrEntryNotFound)
	})

	for _, tc := range []struct {
		name   string
		events []any
	}{
		{"cancelled", []any{checkedIn, cancelled}},
		{"no_show", []any{checkedIn, called, noShow}},
		{"completed", []any{checkedIn, called, completed}},
	} {
		t.Run("cancel from "+tc.name+" rejected", func(t *testing.T) {
			spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
				Given(tc.events...).
				When(eid.String(), domain.CancelQueueEntryCommand{EntryID: eid, Reason: "x", CancelledAt: now}, domain.DecideCancelQueueEntry).
				ThenErrorIs(domain.ErrInvalidStateTransition)
		})
	}

	t.Run("no show unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			When(eid.String(), domain.MarkNoShowCommand{EntryID: eid, MarkedAt: now}, domain.DecideMarkNoShow).
			ThenErrorIs(domain.ErrEntryNotFound)
	})

	for _, tc := range []struct {
		name   string
		events []any
	}{
		{"waiting", []any{checkedIn}},
		{"cancelled", []any{checkedIn, cancelled}},
		{"completed", []any{checkedIn, called, completed}},
	} {
		t.Run("no show from "+tc.name+" rejected", func(t *testing.T) {
			spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
				Given(tc.events...).
				When(eid.String(), domain.MarkNoShowCommand{EntryID: eid, MarkedAt: now}, domain.DecideMarkNoShow).
				ThenErrorIs(domain.ErrInvalidStateTransition)
		})
	}

	t.Run("no show from called", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, called).
			When(eid.String(), domain.MarkNoShowCommand{EntryID: eid, MarkedAt: now}, domain.DecideMarkNoShow).
			Then(noShow)
	})

	t.Run("complete unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			When(eid.String(), domain.CompleteQueueEntryCommand{EntryID: eid, ConsultationID: cid, CompletedAt: now}, domain.DecideCompleteQueueEntry).
			ThenErrorIs(domain.ErrEntryNotFound)
	})

	t.Run("complete from waiting rejected", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn).
			When(eid.String(), domain.CompleteQueueEntryCommand{EntryID: eid, ConsultationID: cid, CompletedAt: now}, domain.DecideCompleteQueueEntry).
			ThenErrorIs(domain.ErrInvalidStateTransition)
	})

	t.Run("complete happy path from called", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, called).
			When(eid.String(), domain.CompleteQueueEntryCommand{EntryID: eid, ConsultationID: cid, CompletedAt: now}, domain.DecideCompleteQueueEntry).
			Then(completed)
	})

	t.Run("complete idempotent noop", func(t *testing.T) {
		spectest.For(t, domain.QueueEntryInitial, domain.QueueEntryEvolve).
			Given(checkedIn, called, completed).
			When(eid.String(), domain.CompleteQueueEntryCommand{EntryID: eid, ConsultationID: cid, CompletedAt: now}, domain.DecideCompleteQueueEntry).
			Then()
	})
}

func TestKioskCredential(t *testing.T) {
	kid := uuid.MustParse("44444444-4444-4444-8444-444444444444")
	now := time.Date(2026, 12, 26, 10, 10, 0, 0, time.UTC)

	issued := v1.KioskCredentialIssued{CredentialID: kid, KioskLabel: "Lobby-1", SecretMaterial: "secret-v1", KeyVersion: 1, IssuedAt: now}
	revoked := v1.KioskCredentialRevoked{CredentialID: kid, Reason: "lost", RevokedAt: now}

	t.Run("issue happy path", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			When(kid.String(), domain.IssueKioskCredentialCommand{
				CredentialID: kid, KioskLabel: "Lobby-1", SecretMaterial: "secret-v1", KeyVersion: 1, IssuedAt: now,
			}, domain.DecideIssueKioskCredential).
			Then(issued)
	})

	t.Run("issue empty label rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			When(kid.String(), domain.IssueKioskCredentialCommand{
				CredentialID: kid, KioskLabel: " ", SecretMaterial: "secret-v1", KeyVersion: 1, IssuedAt: now,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrInvalidKioskLabel)
	})

	t.Run("issue empty secret rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			When(kid.String(), domain.IssueKioskCredentialCommand{
				CredentialID: kid, KioskLabel: "Lobby-1", SecretMaterial: " ", KeyVersion: 1, IssuedAt: now,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredential)
	})

	t.Run("issue duplicate rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued).
			When(kid.String(), domain.IssueKioskCredentialCommand{
				CredentialID: kid, KioskLabel: "Lobby-1", SecretMaterial: "secret-v1", KeyVersion: 1, IssuedAt: now,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrCredentialExists)
	})

	t.Run("rotate unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			When(kid.String(), domain.RotateKioskCredentialCommand{
				CredentialID: kid, SecretMaterial: "secret-v2", KeyVersion: 2, RotatedAt: now,
			}, domain.DecideRotateKioskCredential).
			ThenErrorIs(domain.ErrCredentialNotFound)
	})

	t.Run("rotate empty secret rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued).
			When(kid.String(), domain.RotateKioskCredentialCommand{
				CredentialID: kid, SecretMaterial: " ", KeyVersion: 2, RotatedAt: now,
			}, domain.DecideRotateKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredential)
	})

	t.Run("issue and rotate", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued).
			When(kid.String(), domain.RotateKioskCredentialCommand{
				CredentialID: kid, SecretMaterial: "secret-v2", KeyVersion: 2, RotatedAt: now,
			}, domain.DecideRotateKioskCredential).
			Then(v1.KioskCredentialRotated{CredentialID: kid, SecretMaterial: "secret-v2", KeyVersion: 2, RotatedAt: now})
	})

	t.Run("rotate revoked rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued, revoked).
			When(kid.String(), domain.RotateKioskCredentialCommand{
				CredentialID: kid, SecretMaterial: "secret-v2", KeyVersion: 2, RotatedAt: now,
			}, domain.DecideRotateKioskCredential).
			ThenErrorIs(domain.ErrCredentialRevoked)
	})

	t.Run("revoke happy path", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued).
			When(kid.String(), domain.RevokeKioskCredentialCommand{CredentialID: kid, Reason: "lost", RevokedAt: now}, domain.DecideRevokeKioskCredential).
			Then(revoked)
	})

	t.Run("revoke unknown rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			When(kid.String(), domain.RevokeKioskCredentialCommand{CredentialID: kid, Reason: "lost", RevokedAt: now}, domain.DecideRevokeKioskCredential).
			ThenErrorIs(domain.ErrCredentialNotFound)
	})

	t.Run("revoke already revoked rejected", func(t *testing.T) {
		spectest.For(t, domain.KioskCredentialInitial, domain.KioskCredentialEvolve).
			Given(issued, revoked).
			When(kid.String(), domain.RevokeKioskCredentialCommand{CredentialID: kid, Reason: "lost", RevokedAt: now}, domain.DecideRevokeKioskCredential).
			ThenErrorIs(domain.ErrCredentialRevoked)
	})
}
