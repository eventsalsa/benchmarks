package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

func TestKioskCredentialBoundaries(t *testing.T) {
	spec := spectest.For[domain.KioskCredentialState, any](t, domain.InitialKioskCredentialState, domain.EvolveKioskCredential)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	issued := eventsv1.KioskCredentialIssued{
		CredentialID: "c1", KioskID: "k1", LocationID: "loc1", SecretHash: "hash-1", KeyVersion: 1, IssuedAt: now,
	}

	t.Run("rule 19 issue emits credential issued", func(t *testing.T) {
		spec.When("c1", domain.IssueKioskCredential{
			CredentialID: "c1", KioskID: "k1", LocationID: "loc1", SecretHash: "hash-1", KeyVersion: 1, IssuedAt: now,
		}, domain.DecideIssueKioskCredential).
			Then(issued).
			ThenState(func(state domain.KioskCredentialState) {
				if !state.Exists || state.KeyVersion != 1 || state.SecretHash != "hash-1" {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})

	t.Run("rule 20 duplicate and invalid issuance refused", func(t *testing.T) {
		spec.Given(issued).
			When("c1", domain.IssueKioskCredential{CredentialID: "c1", KioskID: "k1", LocationID: "loc1", SecretHash: "hash-2", KeyVersion: 1, IssuedAt: now}, domain.DecideIssueKioskCredential).
			ThenErrorIs(domain.ErrKioskCredentialAlreadyExists)
		base := domain.IssueKioskCredential{CredentialID: "c2", KioskID: "k1", LocationID: "loc1", SecretHash: "hash", KeyVersion: 1, IssuedAt: now}
		cases := []struct {
			name string
			cmd  domain.IssueKioskCredential
		}{
			{"empty credential", func() domain.IssueKioskCredential { c := base; c.CredentialID = " "; return c }()},
			{"empty kiosk", func() domain.IssueKioskCredential { c := base; c.KioskID = ""; return c }()},
			{"empty location", func() domain.IssueKioskCredential { c := base; c.LocationID = ""; return c }()},
			{"empty hash", func() domain.IssueKioskCredential { c := base; c.SecretHash = " "; return c }()},
			{"wrong key version", func() domain.IssueKioskCredential { c := base; c.KeyVersion = 2; return c }()},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				spec.When("c2", tc.cmd, domain.DecideIssueKioskCredential).ThenErrorIs(domain.ErrInvalidKioskCredential)
			})
		}
	})

	t.Run("rule 21 rotate unknown credential refused", func(t *testing.T) {
		spec.When("c1", domain.RotateKioskCredential{CredentialID: "c1", SecretHash: "hash-2", RotatedAt: now}, domain.DecideRotateKioskCredential).
			ThenErrorIs(domain.ErrKioskCredentialNotFound)
	})

	t.Run("rule 22 rotate invalid secret hash refused", func(t *testing.T) {
		rotatedAt := now.Add(time.Minute)
		spec.Given(issued).
			When("c1", domain.RotateKioskCredential{CredentialID: "c1", SecretHash: " ", RotatedAt: rotatedAt}, domain.DecideRotateKioskCredential).
			ThenErrorIs(domain.ErrInvalidKioskCredential)
	})

	t.Run("rule 23 rotate increments version and invalidates previous secret", func(t *testing.T) {
		rotatedAt := now.Add(time.Minute)
		spec.Given(issued).
			When("c1", domain.RotateKioskCredential{CredentialID: "c1", SecretHash: "hash-2", RotatedAt: rotatedAt}, domain.DecideRotateKioskCredential).
			Then(eventsv1.KioskCredentialRotated{
				CredentialID: "c1", KioskID: "k1", LocationID: "loc1", SecretHash: "hash-2", KeyVersion: 2, RotatedAt: rotatedAt,
			}).
			ThenState(func(state domain.KioskCredentialState) {
				if state.KeyVersion != 2 || state.SecretHash != "hash-2" {
					t.Fatalf("unexpected state: %+v", state)
				}
			})
	})
}
