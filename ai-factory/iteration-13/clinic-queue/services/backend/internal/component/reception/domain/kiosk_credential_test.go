package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func TestKioskCredentialRules(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	exp := now.Add(time.Hour)
	spec := spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential)

	t.Run("Rule13_IssueKioskCredential", func(t *testing.T) {
		spec.Given().
			When("c-1", domain.IssueKioskCredential{
				CredentialID:  "c-1",
				PatientID:     "p-1",
				VerifierHash:  "hash",
				ExpiresAt:     exp,
				IssuedAt:      now,
				PatientActive: false,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrPatientNotActive)

		spec.Given().
			When("c-1", domain.IssueKioskCredential{
				CredentialID:  "c-1",
				PatientID:     "p-1",
				VerifierHash:  "hash",
				ExpiresAt:     now.Add(-time.Minute),
				IssuedAt:      now,
				PatientActive: true,
			}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrInvalidCredentialRequest)

		spec.Given().
			When("c-1", domain.IssueKioskCredential{
				CredentialID:  "c-1",
				PatientID:     "p-1",
				VerifierHash:  "hash",
				ExpiresAt:     exp,
				IssuedAt:      now,
				PatientActive: true,
			}, domain.DecideIssueKioskCredential).
			Then(eventsv1.KioskCredentialIssued{
				CredentialID: "c-1",
				PatientID:    "p-1",
				VerifierHash: "hash",
				ExpiresAt:    exp,
				IssuedAt:     now,
			})
	})

	t.Run("Rule14_VerifyKioskCredential", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.VerifyKioskCredential{CredentialID: "c-missing", SecretMatches: true, VerifiedAt: now}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialNotFound)

		spec.Given(
			eventsv1.KioskCredentialIssued{CredentialID: "c-1", PatientID: "p-1", VerifierHash: "hash", ExpiresAt: exp, IssuedAt: now},
			eventsv1.KioskCredentialRevoked{CredentialID: "c-1", PatientID: "p-1", Reason: "manual", RevokedAt: now.Add(time.Minute)},
		).
			When("c-1", domain.VerifyKioskCredential{CredentialID: "c-1", SecretMatches: true, VerifiedAt: now.Add(2 * time.Minute)}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialRevoked)

		spec.Given(
			eventsv1.KioskCredentialIssued{CredentialID: "c-1", PatientID: "p-1", VerifierHash: "hash", ExpiresAt: exp, IssuedAt: now},
		).
			When("c-1", domain.VerifyKioskCredential{CredentialID: "c-1", SecretMatches: true, VerifiedAt: exp}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrCredentialExpired)

		spec.Given(
			eventsv1.KioskCredentialIssued{CredentialID: "c-1", PatientID: "p-1", VerifierHash: "hash", ExpiresAt: exp, IssuedAt: now},
			eventsv1.KioskCredentialVerificationFailed{CredentialID: "c-1", PatientID: "p-1", FailedAttempts: 2, FailedAt: now.Add(time.Minute)},
		).
			When("c-1", domain.VerifyKioskCredential{CredentialID: "c-1", SecretMatches: true, VerifiedAt: now.Add(2 * time.Minute)}, domain.DecideVerifyKioskCredential).
			Then(eventsv1.KioskCredentialVerified{
				CredentialID: "c-1",
				PatientID:    "p-1",
				VerifiedAt:   now.Add(2 * time.Minute),
			}).
			ThenState(func(st domain.KioskCredential) {
				if st.FailedAttempts != 0 {
					t.Fatalf("expected failed attempts reset to 0, got %d", st.FailedAttempts)
				}
			})

		spec.Given(
			eventsv1.KioskCredentialIssued{CredentialID: "c-1", PatientID: "p-1", VerifierHash: "hash", ExpiresAt: exp, IssuedAt: now},
			eventsv1.KioskCredentialVerificationFailed{CredentialID: "c-1", PatientID: "p-1", FailedAttempts: 4, FailedAt: now.Add(time.Minute)},
		).
			When("c-1", domain.VerifyKioskCredential{CredentialID: "c-1", SecretMatches: false, VerifiedAt: now.Add(2 * time.Minute)}, domain.DecideVerifyKioskCredential).
			Then(eventsv1.KioskCredentialVerificationFailed{
				CredentialID:   "c-1",
				PatientID:      "p-1",
				FailedAttempts: 5,
				FailedAt:       now.Add(2 * time.Minute),
			})
	})

	t.Run("Rule15_LockoutPolicy", func(t *testing.T) {
		if cmd := domain.KioskCredentialLockoutPolicy(eventsv1.KioskCredentialVerificationFailed{
			CredentialID: "c-1", FailedAttempts: 4, FailedAt: now,
		}); cmd != nil {
			t.Fatalf("expected nil below threshold, got %+v", cmd)
		}
		cmd := domain.KioskCredentialLockoutPolicy(eventsv1.KioskCredentialVerificationFailed{
			CredentialID: "c-1", FailedAttempts: 5, FailedAt: now,
		})
		if cmd == nil || cmd.CredentialID != "c-1" || cmd.Reason != domain.RevokeReasonLockout {
			t.Fatalf("expected lockout revoke command, got %+v", cmd)
		}
	})

	t.Run("Rule16_RevokeIdempotent", func(t *testing.T) {
		spec.Given().
			When("c-missing", domain.RevokeKioskCredential{CredentialID: "c-missing", RevokedAt: now}, domain.DecideRevokeKioskCredential).
			ThenErrorIs(domain.ErrCredentialNotFound)

		spec.Given(
			eventsv1.KioskCredentialIssued{CredentialID: "c-1", PatientID: "p-1", VerifierHash: "hash", ExpiresAt: exp, IssuedAt: now},
			eventsv1.KioskCredentialRevoked{CredentialID: "c-1", PatientID: "p-1", Reason: "manual", RevokedAt: now.Add(time.Minute)},
		).
			When("c-1", domain.RevokeKioskCredential{CredentialID: "c-1", Reason: "manual", RevokedAt: now.Add(2 * time.Minute)}, domain.DecideRevokeKioskCredential).
			ThenNoEvents()
	})

	t.Run("Rule17_ErasurePolicy", func(t *testing.T) {
		cmds := domain.KioskCredentialErasurePolicy(eventsv1.PatientErased{
			PatientID: "p-1", ErasedAt: now, Reason: "gdpr",
		}, []string{"c-1", "c-2"})
		if len(cmds) != 2 || cmds[0].Reason != domain.RevokeReasonPatientErased || cmds[1].CredentialID != "c-2" {
			t.Fatalf("unexpected erasure revoke commands: %+v", cmds)
		}
		if empty := domain.KioskCredentialErasurePolicy(eventsv1.PatientErased{PatientID: "p-1", ErasedAt: now}, nil); len(empty) != 0 {
			t.Fatalf("expected empty commands, got %+v", empty)
		}
	})
}
