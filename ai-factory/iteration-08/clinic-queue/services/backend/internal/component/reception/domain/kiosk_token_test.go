package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

var kioskTime = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func newKioskSpec(t *testing.T) *spectest.Spec[domain.KioskTokenState, v1.Event] {
	t.Helper()
	return spectest.For[domain.KioskTokenState, v1.Event](t, domain.InitialKioskToken, domain.EvolveKioskToken)
}

func TestIssueKioskToken(t *testing.T) {
	spec := newKioskSpec(t)
	cmd := domain.IssueKioskToken{KioskID: "kiosk-1", Token: "secret-1", IssuedAt: kioskTime}
	issued := v1.KioskTokenIssued{KioskID: "kiosk-1", Token: "secret-1", IssuedAt: kioskTime}
	spec.When("kiosk-1", cmd, domain.DecideIssueKioskToken).
		Then(issued).
		ThenState(func(state domain.KioskTokenState) {
			if !state.Active || state.Token != "secret-1" || state.Purged {
				t.Fatalf("unexpected state: %+v", state)
			}
		})

	spec.Given(issued).
		When("kiosk-1", cmd, domain.DecideIssueKioskToken).
		ThenNoEvents()

	purged := v1.KioskTokenPurged{KioskID: "kiosk-1", PurgedAt: kioskTime}
	spec.Given(issued, purged).
		When("kiosk-1", cmd, domain.DecideIssueKioskToken).
		Then(v1.KioskTokenIssued{KioskID: "kiosk-1", Token: "secret-1", IssuedAt: kioskTime})
}

func TestRotateKioskToken(t *testing.T) {
	spec := newKioskSpec(t)
	issued := v1.KioskTokenIssued{KioskID: "kiosk-1", Token: "secret-1", IssuedAt: kioskTime}
	cmd := domain.RotateKioskToken{KioskID: "kiosk-1", Token: "secret-2", RotatedAt: kioskTime}
	spec.Given(issued).
		When("kiosk-1", cmd, domain.DecideRotateKioskToken).
		Then(v1.KioskTokenRotated{KioskID: "kiosk-1", Token: "secret-2", RotatedAt: kioskTime})

	spec.When("kiosk-1", cmd, domain.DecideRotateKioskToken).
		ThenErrorIs(domain.ErrKioskTokenNotActive)

	purged := v1.KioskTokenPurged{KioskID: "kiosk-1", PurgedAt: kioskTime}
	spec.Given(issued, purged).
		When("kiosk-1", cmd, domain.DecideRotateKioskToken).
		ThenErrorIs(domain.ErrKioskTokenNotActive)
}

func TestPurgeKioskToken(t *testing.T) {
	spec := newKioskSpec(t)
	issued := v1.KioskTokenIssued{KioskID: "kiosk-1", Token: "secret-1", IssuedAt: kioskTime}
	cmd := domain.PurgeKioskToken{KioskID: "kiosk-1", PurgedAt: kioskTime}
	spec.Given(issued).
		When("kiosk-1", cmd, domain.DecidePurgeKioskToken).
		Then(v1.KioskTokenPurged{KioskID: "kiosk-1", PurgedAt: kioskTime}).
		ThenState(func(state domain.KioskTokenState) {
			if state.Active || !state.Purged || state.Token != "" {
				t.Fatalf("expected purged redacted state, got %+v", state)
			}
		})

	purged := v1.KioskTokenPurged{KioskID: "kiosk-1", PurgedAt: kioskTime}
	spec.Given(issued, purged).
		When("kiosk-1", cmd, domain.DecidePurgeKioskToken).
		ThenNoEvents()

	spec.When("kiosk-1", cmd, domain.DecidePurgeKioskToken).
		ThenErrorIs(domain.ErrKioskTokenNotFound)
}
