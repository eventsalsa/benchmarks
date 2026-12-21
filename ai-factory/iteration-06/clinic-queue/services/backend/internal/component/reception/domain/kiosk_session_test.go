package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

func TestKioskTokenRule1RejectsBlankKioskIDOrSecret(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	valid := domain.IssueKioskToken{
		KioskID:     "k-1",
		TokenSecret: "secret-token",
		IssuedAt:    fixedNow,
	}

	cases := []struct {
		name   string
		mutate func(*domain.IssueKioskToken)
	}{
		{name: "empty kiosk_id", mutate: func(c *domain.IssueKioskToken) { c.KioskID = "" }},
		{name: "whitespace kiosk_id", mutate: func(c *domain.IssueKioskToken) { c.KioskID = " \t " }},
		{name: "empty token_secret", mutate: func(c *domain.IssueKioskToken) { c.TokenSecret = "" }},
		{name: "whitespace token_secret", mutate: func(c *domain.IssueKioskToken) { c.TokenSecret = " \n " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := valid
			tc.mutate(&cmd)
			spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
				When("k-1", cmd, domain.DecideIssueKioskToken).
				ThenErrorIs(domain.ErrInvalidKioskToken)
		})
	}
}

func TestKioskTokenRule1EmitsKioskTokenIssued(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cmd := domain.IssueKioskToken{
		KioskID:     "k-1",
		TokenSecret: "secret-token",
		IssuedAt:    fixedNow,
	}

	spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
		When("k-1", cmd, domain.DecideIssueKioskToken).
		Then(eventsv1.KioskTokenIssued{
			KioskID:     "k-1",
			TokenSecret: "secret-token",
			IssuedAt:    fixedNow,
		}).
		ThenState(func(state domain.KioskSession) {
			if !state.Issued || !state.Active || !state.IssuedAt.Equal(fixedNow) {
				t.Fatalf("unexpected kiosk state: %+v", state)
			}
		})
}

func TestKioskTokenRule2ReissueAllowedForActiveKiosk(t *testing.T) {
	t.Parallel()

	issuedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	reissuedAt := issuedAt.Add(time.Hour)
	issued := eventsv1.KioskTokenIssued{
		KioskID:     "k-1",
		TokenSecret: "secret-v1",
		IssuedAt:    issuedAt,
	}

	spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
		Given(issued).
		When("k-1", domain.IssueKioskToken{
			KioskID:     "k-1",
			TokenSecret: "secret-v2",
			IssuedAt:    reissuedAt,
		}, domain.DecideIssueKioskToken).
		Then(eventsv1.KioskTokenIssued{
			KioskID:     "k-1",
			TokenSecret: "secret-v2",
			IssuedAt:    reissuedAt,
		}).
		ThenState(func(state domain.KioskSession) {
			if !state.Issued || !state.Active || !state.IssuedAt.Equal(reissuedAt) {
				t.Fatalf("unexpected reissued kiosk state: %+v", state)
			}
		})
}

func TestKioskTokenRule3RevokeUnknownKioskSession(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
		When("k-missing", domain.RevokeKioskToken{
			KioskID:   "k-missing",
			RevokedAt: fixedNow,
		}, domain.DecideRevokeKioskToken).
		ThenErrorIs(domain.ErrKioskSessionNotFound)
}

func TestKioskTokenRule4RevokeAlreadyRevokedIsNoop(t *testing.T) {
	t.Parallel()

	issuedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	revokedAt := issuedAt.Add(time.Hour)
	issued := eventsv1.KioskTokenIssued{
		KioskID:     "k-1",
		TokenSecret: "secret-v1",
		IssuedAt:    issuedAt,
	}
	revoked := eventsv1.KioskTokenRevoked{
		KioskID:   "k-1",
		RevokedAt: revokedAt,
	}

	spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
		Given(issued, revoked).
		When("k-1", domain.RevokeKioskToken{
			KioskID:   "k-1",
			RevokedAt: revokedAt.Add(time.Minute),
		}, domain.DecideRevokeKioskToken).
		ThenNoEvents()
}

func TestKioskTokenRevokeEmitsKioskTokenRevoked(t *testing.T) {
	t.Parallel()

	issuedAt := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	revokedAt := issuedAt.Add(time.Hour)
	issued := eventsv1.KioskTokenIssued{
		KioskID:     "k-1",
		TokenSecret: "secret-v1",
		IssuedAt:    issuedAt,
	}

	spectest.For(t, domain.InitialKioskSession, domain.EvolveKioskSession).
		Given(issued).
		When("k-1", domain.RevokeKioskToken{
			KioskID:   "k-1",
			RevokedAt: revokedAt,
		}, domain.DecideRevokeKioskToken).
		Then(eventsv1.KioskTokenRevoked{
			KioskID:   "k-1",
			RevokedAt: revokedAt,
		}).
		ThenState(func(state domain.KioskSession) {
			if !state.Issued || state.Active || !state.RevokedAt.Equal(revokedAt) {
				t.Fatalf("unexpected revoked kiosk state: %+v", state)
			}
		})
}
