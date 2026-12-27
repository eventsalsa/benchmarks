package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

func TestKioskCredentialRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	hash := []byte("0123456789abcdef0123456789abcdef")
	wrongHash := []byte("fedcba9876543210fedcba9876543210")

	t.Run("rule 14: issue valid credential", func(t *testing.T) {
		t.Parallel()
		spec := spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential)
		spec.Given().
			When("k-1", domain.IssueKioskCredential{
				CredentialID: "k-1",
				KioskID:      "lobby-1",
				Label:        "Front Desk Kiosk",
				SecretHash:   hash,
				ExpiresAt:    now.Add(24 * time.Hour),
				IssuedAt:     now,
			}, domain.DecideIssueKioskCredential).
			Then(eventsv1.KioskCredentialIssued{
				CredentialID: "k-1",
				KioskID:      "lobby-1",
				Label:        "Front Desk Kiosk",
				ExpiresAt:    now.Add(24 * time.Hour),
				IssuedAt:     now,
			})
	})

	t.Run("rule 14: invalid issue parameters rejected", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			cmd  domain.IssueKioskCredential
		}{
			{"past expiry", domain.IssueKioskCredential{CredentialID: "k-1", KioskID: "lobby-1", Label: "Past Expiry", SecretHash: hash, ExpiresAt: now.Add(-time.Minute), IssuedAt: now}},
			{"empty kiosk_id", domain.IssueKioskCredential{CredentialID: "k-1", KioskID: "   ", Label: "Lobby", SecretHash: hash, ExpiresAt: now.Add(time.Hour), IssuedAt: now}},
			{"empty label", domain.IssueKioskCredential{CredentialID: "k-1", KioskID: "lobby-1", Label: "  ", SecretHash: hash, ExpiresAt: now.Add(time.Hour), IssuedAt: now}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				spec := spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential)
				spec.Given().
					When("k-1", tc.cmd, domain.DecideIssueKioskCredential).
					ThenErrorIs(domain.ErrInvalidKioskCredentialParameters)
			})
		}
	})

	t.Run("rule 15: verify valid active credential succeeds", func(t *testing.T) {
		t.Parallel()
		initWithHash := func(id string) domain.KioskCredential {
			c := domain.InitialKioskCredential(id)
			c.SecretHash = hash
			return c
		}
		spec := spectest.For(t, initWithHash, domain.EvolveKioskCredential)
		spec.Given(eventsv1.KioskCredentialIssued{
			CredentialID: "k-1",
			KioskID:      "lobby-1",
			Label:        "Front Desk Kiosk",
			ExpiresAt:    now.Add(time.Hour),
			IssuedAt:     now,
		}).When("k-1", domain.VerifyKioskCredential{
			CredentialID:  "k-1",
			PresentedHash: hash,
			VerifiedAt:    now.Add(time.Minute),
		}, domain.DecideVerifyKioskCredential).
			Then(eventsv1.KioskCredentialVerified{
				CredentialID: "k-1",
				KioskID:      "lobby-1",
				VerifiedAt:   now.Add(time.Minute),
			})
	})

	t.Run("rule 15: missing, wrong hash, and expired all reject uniformly", func(t *testing.T) {
		t.Parallel()
		specMissing := spectest.For(t, domain.InitialKioskCredential, domain.EvolveKioskCredential)
		specMissing.Given().
			When("k-missing", domain.VerifyKioskCredential{CredentialID: "k-missing", PresentedHash: hash, VerifiedAt: now}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidOrInactiveKioskCredential)

		initWithHash := func(id string) domain.KioskCredential {
			c := domain.InitialKioskCredential(id)
			c.SecretHash = hash
			return c
		}
		specWrong := spectest.For(t, initWithHash, domain.EvolveKioskCredential)
		specWrong.Given(eventsv1.KioskCredentialIssued{
			CredentialID: "k-1", KioskID: "lobby-1", Label: "K", ExpiresAt: now.Add(time.Hour), IssuedAt: now,
		}).When("k-1", domain.VerifyKioskCredential{CredentialID: "k-1", PresentedHash: wrongHash, VerifiedAt: now.Add(time.Minute)}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidOrInactiveKioskCredential)

		specExpired := spectest.For(t, initWithHash, domain.EvolveKioskCredential)
		specExpired.Given(eventsv1.KioskCredentialIssued{
			CredentialID: "k-1", KioskID: "lobby-1", Label: "K", ExpiresAt: now.Add(time.Minute), IssuedAt: now,
		}).When("k-1", domain.VerifyKioskCredential{CredentialID: "k-1", PresentedHash: hash, VerifiedAt: now.Add(2 * time.Minute)}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidOrInactiveKioskCredential)

		initRevoked := func(id string) domain.KioskCredential {
			c := domain.InitialKioskCredential(id)
			c.SecretHash = hash
			c.Status = domain.KioskCredentialStatusRevoked
			c.ExpiresAt = now.Add(time.Hour)
			return c
		}
		specRevoked := spectest.For(t, initRevoked, domain.EvolveKioskCredential)
		specRevoked.Given().
			When("k-1", domain.VerifyKioskCredential{CredentialID: "k-1", PresentedHash: hash, VerifiedAt: now.Add(time.Minute)}, domain.DecideVerifyKioskCredential).
			ThenErrorIs(domain.ErrInvalidOrInactiveKioskCredential)
	})
}
