package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

func strPtr(s string) *string { return &s }

func TestPatientRules(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	patientID := uuid.New()
	pid := patientID.String()

	t.Run("rule 1: register patient succeeds with trimmed full name", func(t *testing.T) {
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given().
			When(pid, domain.RegisterPatient{
				PatientID:    patientID,
				FullName:     "  Alice Smith  ",
				Email:        strPtr("  alice@example.org "),
				Phone:        strPtr(" +1-555-0100 "),
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			Then(eventsv1.PatientRegistered{
				PatientID:    patientID,
				FullName:     "Alice Smith",
				Email:        strPtr("alice@example.org"),
				Phone:        strPtr("+1-555-0100"),
				RegisteredAt: now,
			})
	})

	t.Run("rule 1: empty or whitespace full name rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given().
			When(pid, domain.RegisterPatient{
				PatientID:    patientID,
				FullName:     "   ",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrInvalidPatientDetails)
	})

	t.Run("rule 2: duplicate email rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given().
			When(pid, domain.RegisterPatient{
				PatientID:    patientID,
				FullName:     "Bob Jones",
				Email:        strPtr("alice@example.org"),
				EmailTaken:   true,
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrDuplicateEmail)
	})

	t.Run("rule 3: re-registering erased patient ID rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given(
				eventsv1.PatientRegistered{PatientID: patientID, FullName: "Alice", RegisteredAt: now},
				eventsv1.PatientPersonalDataErased{PatientID: patientID, ErasedAt: now.Add(time.Minute)},
			).
			When(pid, domain.RegisterPatient{
				PatientID:    patientID,
				FullName:     "Alice Again",
				RegisteredAt: now.Add(2 * time.Minute),
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrPatientAlreadyErased)
	})

	t.Run("rule 5: erasing missing patient rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given().
			When(pid, domain.ErasePatientPersonalData{
				PatientID: patientID,
				ErasedAt:  now,
			}, domain.DecideErasePatientPersonalData).
			ThenErrorIs(domain.ErrPatientNotFound)
	})

	t.Run("rule 5 & 6: erase emits PatientPersonalDataErased and repeat is idempotent", func(t *testing.T) {
		erasedAt := now.Add(time.Minute)
		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given(eventsv1.PatientRegistered{
				PatientID:    patientID,
				FullName:     "Alice",
				Email:        strPtr("alice@example.org"),
				RegisteredAt: now,
			}).
			When(pid, domain.ErasePatientPersonalData{
				PatientID: patientID,
				ErasedAt:  erasedAt,
			}, domain.DecideErasePatientPersonalData).
			Then(eventsv1.PatientPersonalDataErased{
				PatientID: patientID,
				ErasedAt:  erasedAt,
			})

		spectest.For(t, domain.InitialPatient, domain.EvolvePatient).
			Given(
				eventsv1.PatientRegistered{PatientID: patientID, FullName: "Alice", RegisteredAt: now},
				eventsv1.PatientPersonalDataErased{PatientID: patientID, ErasedAt: erasedAt},
			).
			When(pid, domain.ErasePatientPersonalData{
				PatientID: patientID,
				ErasedAt:  erasedAt.Add(time.Minute),
			}, domain.DecideErasePatientPersonalData).
			Then()
	})

	t.Run("rule 7: erased patient state redacts PII", func(t *testing.T) {
		s := domain.InitialPatient(pid)
		s = domain.EvolvePatient(s, eventsv1.PatientRegistered{
			PatientID:    patientID,
			FullName:     "Alice",
			Email:        strPtr("alice@example.org"),
			Phone:        strPtr("555-0100"),
			RegisteredAt: now,
		})
		s = domain.EvolvePatient(s, eventsv1.PatientPersonalDataErased{
			PatientID: patientID,
			ErasedAt:  now.Add(time.Minute),
		})
		if !s.Erased || s.FullName != "" || s.Email != nil || s.Phone != nil {
			t.Fatalf("expected redacted state, got %+v", s)
		}
	})
}

func TestClinicQueueRules(t *testing.T) {
	now := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)
	date := "2026-12-26"
	p1 := uuid.New()
	p2 := uuid.New()
	t1 := uuid.New()
	t2 := uuid.New()

	t.Run("rule 8 & 9: check-in enforces patient exists and not erased", func(t *testing.T) {
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CheckInPatient{
				QueueDate:     date,
				TicketID:      t1,
				PatientID:     p1,
				CheckedInAt:   now,
				PatientExists: false,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientNotFound)

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CheckInPatient{
				QueueDate:     date,
				TicketID:      t1,
				PatientID:     p1,
				CheckedInAt:   now,
				PatientExists: true,
				PatientErased: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientErased)

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CheckInPatient{
				QueueDate:     date,
				TicketID:      t1,
				PatientID:     p1,
				CheckedInAt:   now,
				PatientExists: true,
			}, domain.DecideCheckInPatient).
			Then(eventsv2.PatientCheckedIn{
				QueueDate:      date,
				TicketID:       t1,
				PatientID:      p1,
				SequenceNumber: 1,
				Priority:       domain.PriorityRoutine,
				CheckedInAt:    now,
			})
	})

	t.Run("rule 10: priority tiers, omitted default, and invalid priority rejected", func(t *testing.T) {
		for _, p := range []string{domain.PriorityRoutine, domain.PriorityUrgent, domain.PriorityEmergency} {
			spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
				Given().
				When(date, domain.CheckInPatient{
					QueueDate:     date,
					TicketID:      t1,
					PatientID:     p1,
					Priority:      p,
					CheckedInAt:   now,
					PatientExists: true,
				}, domain.DecideCheckInPatient).
				Then(eventsv2.PatientCheckedIn{
					QueueDate:      date,
					TicketID:       t1,
					PatientID:      p1,
					SequenceNumber: 1,
					Priority:       p,
					CheckedInAt:    now,
				})
		}

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CheckInPatient{
				QueueDate:     date,
				TicketID:      t1,
				PatientID:     p1,
				Priority:      "critical",
				CheckedInAt:   now,
				PatientExists: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrInvalidPriority)
	})

	t.Run("rule 10: legacy v1 PatientCheckedIn evolves with routine priority", func(t *testing.T) {
		s := domain.InitialClinicQueue(date)
		s = domain.EvolveClinicQueue(s, eventsv1.PatientCheckedIn{
			QueueDate:      date,
			TicketID:       t1,
			PatientID:      p1,
			SequenceNumber: 1,
			CheckedInAt:    now,
		})
		if len(s.Tickets) != 1 || s.Tickets[0].Priority != domain.PriorityRoutine {
			t.Fatalf("expected legacy v1 ticket to default to routine, got %+v", s.Tickets)
		}
	})

	t.Run("rule 12: priority-first FIFO call order", func(t *testing.T) {
		p3 := uuid.New()
		p4 := uuid.New()
		t3 := uuid.New()
		t4 := uuid.New()

		// Checked in: p1(routine, seq1), p2(urgent, seq2), p3(emergency, seq3), p4(emergency, seq4)
		// Expected call order: p3(emergency, seq3) -> p4(emergency, seq4) -> p2(urgent, seq2) -> p1(routine, seq1)
		e1 := eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now}
		e2 := eventsv2.PatientCheckedIn{QueueDate: date, TicketID: t2, PatientID: p2, SequenceNumber: 2, Priority: domain.PriorityUrgent, CheckedInAt: now.Add(time.Second)}
		e3 := eventsv2.PatientCheckedIn{QueueDate: date, TicketID: t3, PatientID: p3, SequenceNumber: 3, Priority: domain.PriorityEmergency, CheckedInAt: now.Add(2 * time.Second)}
		e4 := eventsv2.PatientCheckedIn{QueueDate: date, TicketID: t4, PatientID: p4, SequenceNumber: 4, Priority: domain.PriorityEmergency, CheckedInAt: now.Add(3 * time.Second)}

		c3 := eventsv1.PatientCalled{QueueDate: date, TicketID: t3, PatientID: p3, CalledAt: now.Add(time.Minute)}
		c4 := eventsv1.PatientCalled{QueueDate: date, TicketID: t4, PatientID: p4, CalledAt: now.Add(2 * time.Minute)}
		c2 := eventsv1.PatientCalled{QueueDate: date, TicketID: t2, PatientID: p2, CalledAt: now.Add(3 * time.Minute)}
		c1 := eventsv1.PatientCalled{QueueDate: date, TicketID: t1, PatientID: p1, CalledAt: now.Add(4 * time.Minute)}

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(e1, e2, e3, e4).
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: c3.CalledAt}, domain.DecideCallNextPatient).
			Then(c3)
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(e1, e2, e3, e4, c3).
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: c4.CalledAt}, domain.DecideCallNextPatient).
			Then(c4)
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(e1, e2, e3, e4, c3, c4).
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: c2.CalledAt}, domain.DecideCallNextPatient).
			Then(c2)
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(e1, e2, e3, e4, c3, c4, c2).
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: c1.CalledAt}, domain.DecideCallNextPatient).
			Then(c1)
	})

	t.Run("rule 10: duplicate active check-in rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(eventsv1.PatientCheckedIn{
				QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now,
			}).
			When(date, domain.CheckInPatient{
				QueueDate:     date,
				TicketID:      t2,
				PatientID:     p1,
				CheckedInAt:   now.Add(time.Minute),
				PatientExists: true,
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientAlreadyActive)
	})

	t.Run("rule 11: call next FIFO and empty queue rejected", func(t *testing.T) {
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: now}, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEmpty)

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(
				eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now},
				eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t2, PatientID: p2, SequenceNumber: 2, CheckedInAt: now.Add(time.Second)},
			).
			When(date, domain.CallNextPatient{QueueDate: date, CalledAt: now.Add(time.Minute)}, domain.DecideCallNextPatient).
			Then(eventsv1.PatientCalled{
				QueueDate: date,
				TicketID:  t1,
				PatientID: p1,
				CalledAt:  now.Add(time.Minute),
			})
	})

	t.Run("rule 12: cancel ticket rules", func(t *testing.T) {
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now}).
			When(date, domain.CancelTicket{
				QueueDate: date, TicketID: t1, Reason: "left early", CancelledAt: now.Add(time.Minute),
			}, domain.DecideCancelTicket).
			Then(eventsv1.TicketCancelled{
				QueueDate: date, TicketID: t1, PatientID: p1, Reason: "left early", CancelledAt: now.Add(time.Minute),
			})

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(
				eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now},
				eventsv1.TicketCancelled{QueueDate: date, TicketID: t1, PatientID: p1, Reason: "left", CancelledAt: now.Add(time.Minute)},
			).
			When(date, domain.CancelTicket{
				QueueDate: date, TicketID: t1, Reason: "again", CancelledAt: now.Add(2 * time.Minute),
			}, domain.DecideCancelTicket).
			ThenErrorIs(domain.ErrTicketNotCancellable)

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given().
			When(date, domain.CancelTicket{
				QueueDate: date, TicketID: t2, Reason: "missing", CancelledAt: now,
			}, domain.DecideCancelTicket).
			ThenErrorIs(domain.ErrTicketNotFound)
	})

	t.Run("rule 13: no-show requires called ticket", func(t *testing.T) {
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now}).
			When(date, domain.RecordNoShow{QueueDate: date, TicketID: t1, RecordedAt: now.Add(time.Minute)}, domain.DecideRecordNoShow).
			ThenErrorIs(domain.ErrTicketNotCalled)

		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(
				eventsv1.PatientCheckedIn{QueueDate: date, TicketID: t1, PatientID: p1, SequenceNumber: 1, CheckedInAt: now},
				eventsv1.PatientCalled{QueueDate: date, TicketID: t1, PatientID: p1, CalledAt: now.Add(time.Minute)},
			).
			When(date, domain.RecordNoShow{QueueDate: date, TicketID: t1, RecordedAt: now.Add(2 * time.Minute)}, domain.DecideRecordNoShow).
			Then(eventsv1.TicketNoShowRecorded{
				QueueDate: date, TicketID: t1, PatientID: p1, RecordedAt: now.Add(2 * time.Minute),
			})
	})
}

func TestKioskCredentialRules(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	expires := now.Add(time.Hour)
	credID := uuid.New()
	cid := credID.String()
	patientID := uuid.New()
	tokenHash := domain.HashKioskToken("secret-token-123")

	t.Run("rule 15: issue validates patient and expiry", func(t *testing.T) {
		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given().
			When(cid, domain.IssueKioskCredential{
				CredentialID: credID, PatientID: patientID, TokenHash: tokenHash,
				IssuedAt: now, ExpiresAt: now, PatientExists: true,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrInvalidExpiry)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given().
			When(cid, domain.IssueKioskCredential{
				CredentialID: credID, PatientID: patientID, TokenHash: tokenHash,
				IssuedAt: now, ExpiresAt: expires, PatientExists: true, PatientErased: true,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrPatientErased)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given().
			When(cid, domain.IssueKioskCredential{
				CredentialID: credID, PatientID: patientID, TokenHash: tokenHash,
				IssuedAt: now, ExpiresAt: expires, PatientExists: true,
			}, domain.DecideIssueKioskCredential).
			Then(eventsv1.KioskCredentialIssued{
				CredentialID: credID, PatientID: patientID, TokenHash: tokenHash,
				IssuedAt: now, ExpiresAt: expires,
			})
	})

	t.Run("rule 16: verify checks existence, revoked, expiry, and hash", func(t *testing.T) {
		issued := eventsv1.KioskCredentialIssued{
			CredentialID: credID, PatientID: patientID, TokenHash: tokenHash, IssuedAt: now, ExpiresAt: expires,
		}

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given().
			When(cid, domain.VerifyKioskCredential{
				CredentialID: credID, PresentedTokenHash: tokenHash, VerifiedAt: now.Add(time.Minute),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialNotFound)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given(issued, eventsv1.KioskCredentialRevoked{CredentialID: credID, PatientID: patientID, RevokedAt: now.Add(time.Minute)}).
			When(cid, domain.VerifyKioskCredential{
				CredentialID: credID, PresentedTokenHash: tokenHash, VerifiedAt: now.Add(2 * time.Minute),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialRevoked)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given(issued).
			When(cid, domain.VerifyKioskCredential{
				CredentialID: credID, PresentedTokenHash: tokenHash, VerifiedAt: expires,
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialExpired)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given(issued).
			When(cid, domain.VerifyKioskCredential{
				CredentialID: credID, PresentedTokenHash: domain.HashKioskToken("wrong"), VerifiedAt: now.Add(time.Minute),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialInvalid)

		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given(issued).
			When(cid, domain.VerifyKioskCredential{
				CredentialID: credID, PresentedTokenHash: tokenHash, VerifiedAt: now.Add(time.Minute),
			}, domain.DecideVerifyKioskCredential).
			Then(eventsv1.KioskCredentialVerified{
				CredentialID: credID, PatientID: patientID, VerifiedAt: now.Add(time.Minute),
			})
	})

	t.Run("rule 17 & 18: revoke idempotent and erasure policy", func(t *testing.T) {
		issued := eventsv1.KioskCredentialIssued{
			CredentialID: credID, PatientID: patientID, TokenHash: tokenHash, IssuedAt: now, ExpiresAt: expires,
		}
		spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential).
			Given(issued, eventsv1.KioskCredentialRevoked{CredentialID: credID, PatientID: patientID, RevokedAt: now.Add(time.Minute)}).
			When(cid, domain.RevokeKioskCredential{
				CredentialID: credID, RevokedAt: now.Add(2 * time.Minute),
			}, domain.DecideRevokeKioskCredential).
			Then()

		cmds := domain.KioskErasurePolicy(eventsv1.PatientPersonalDataErased{
			PatientID: patientID, ErasedAt: now.Add(5 * time.Minute),
		}, []uuid.UUID{credID})
		if len(cmds) != 1 || cmds[0].CredentialID != credID {
			t.Fatalf("expected 1 revoke command for %s, got %+v", credID, cmds)
		}
	})
}
