package domain_test

import (
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func TestPatientSpec(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	pid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	cid := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	registered := eventsv1.PatientRegistered{
		PatientID:    pid,
		FullName:     "Ada Lovelace",
		Email:        "ada@example.org",
		Phone:        "+15551234567",
		DateOfBirth:  "1990-01-15",
		RegisteredAt: now,
	}
	issued := eventsv1.KioskCredentialIssued{
		PatientID:    pid,
		CredentialID: cid,
		TokenHash:    "hash-abc",
		IssuedAt:     now,
		ExpiresAt:    now.Add(24 * time.Hour),
	}
	revoked := eventsv1.KioskCredentialRevoked{
		PatientID:    pid,
		CredentialID: cid,
		RevokedAt:    now.Add(time.Minute),
	}
	erased := eventsv1.PatientErased{
		PatientID: pid,
		Reason:    "GDPR request",
		ErasedAt:  now.Add(2 * time.Minute),
	}

	spec := spectest.For(t, domain.InitialPatient, domain.EvolvePatient)

	t.Run("register patient canonicalizes email", func(t *testing.T) {
		spec.Given().
			When(pid.String(), domain.RegisterPatientCmd{
				PatientID:    pid,
				FullName:     " Ada Lovelace ",
				Email:        "  ADA@Example.ORG ",
				Phone:        "+15551234567",
				DateOfBirth:  "1990-01-15",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			Then(registered)
	})

	t.Run("register patient rejects invalid email", func(t *testing.T) {
		spec.Given().
			When(pid.String(), domain.RegisterPatientCmd{
				PatientID:    pid,
				FullName:     "Ada",
				Email:        "not-an-email",
				Phone:        "+15551234567",
				DateOfBirth:  "1990-01-15",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrInvalidPatientDetails)
	})

	t.Run("register patient rejects invalid dob", func(t *testing.T) {
		spec.Given().
			When(pid.String(), domain.RegisterPatientCmd{
				PatientID:    pid,
				FullName:     "Ada",
				Email:        "ada@example.org",
				Phone:        "+15551234567",
				DateOfBirth:  "15/01/1990",
				RegisteredAt: now,
			}, domain.DecideRegisterPatient).
			ThenErrorIs(domain.ErrInvalidPatientDetails)
	})

	t.Run("issue and verify kiosk credential", func(t *testing.T) {
		spec.Given(registered).
			When(pid.String(), domain.IssueKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "hash-abc",
				IssuedAt:     now,
				ExpiresAt:    now.Add(24 * time.Hour),
			}, domain.DecideIssueKioskCredential).
			Then(issued)

		spec.Given(registered, issued).
			When(pid.String(), domain.VerifyKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "hash-abc",
				VerifiedAt:   now.Add(time.Hour),
			}, domain.DecideVerifyKioskCredential).
			Then(eventsv1.KioskCredentialVerified{
				PatientID:    pid,
				CredentialID: cid,
				VerifiedAt:   now.Add(time.Hour),
			})
	})

	t.Run("verify rejects revoked, expired, and wrong token", func(t *testing.T) {
		spec.Given(registered, issued, revoked).
			When(pid.String(), domain.VerifyKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "hash-abc",
				VerifiedAt:   now.Add(2 * time.Minute),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredential)

		spec.Given(registered, issued).
			When(pid.String(), domain.VerifyKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "wrong-hash",
				VerifiedAt:   now.Add(time.Minute),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredential)

		spec.Given(registered, issued).
			When(pid.String(), domain.VerifyKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "hash-abc",
				VerifiedAt:   now.Add(25 * time.Hour),
			}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredential)
	})

	t.Run("revoke is idempotent", func(t *testing.T) {
		spec.Given(registered, issued, revoked).
			When(pid.String(), domain.RevokeKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				RevokedAt:    now.Add(2 * time.Minute),
			}, domain.DecideRevokeKioskCredential).
			ThenNoEvents()
	})

	t.Run("erasure is idempotent and blocks subsequent writes", func(t *testing.T) {
		spec.Given(registered).
			When(pid.String(), domain.ErasePatientDataCmd{
				PatientID: pid,
				Reason:    "GDPR request",
				ErasedAt:  now.Add(2 * time.Minute),
			}, domain.DecideErasePatientData).
			Then(erased)

		spec.Given(registered, erased).
			When(pid.String(), domain.ErasePatientDataCmd{
				PatientID: pid,
				Reason:    "GDPR repeat",
				ErasedAt:  now.Add(3 * time.Minute),
			}, domain.DecideErasePatientData).
			ThenNoEvents()

		spec.Given(registered, erased).
			When(pid.String(), domain.IssueKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    "hash-new",
				IssuedAt:     now.Add(3 * time.Minute),
				ExpiresAt:    now.Add(24 * time.Hour),
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrPatientDataErased)
	})
}
