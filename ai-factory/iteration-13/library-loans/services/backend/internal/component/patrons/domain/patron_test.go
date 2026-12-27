package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
)

func TestPatronLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	regEv := events.PatronRegistered{
		PatronID:         "p-1",
		MembershipNumber: "MEM-001",
		FullName:         "Ada Lovelace",
		Email:            "ada@example.org",
		Phone:            "555-0100",
		Address:          "10 Engine Way",
		RegisteredAt:     now,
	}

	// Rule 2: register normalizes email and rejects invalid input
	spec.Given().
		When("p-1", domain.RegisterPatron{
			PatronID:         "p-1",
			MembershipNumber: "MEM-001",
			FullName:         "Ada Lovelace",
			Email:            "  ADA@Example.ORG ",
			Phone:            "555-0100",
			Address:          "10 Engine Way",
			RegisteredAt:     now,
		}, domain.DecideRegisterPatron).
		Then(regEv)

	spec.Given().
		When("p-2", domain.RegisterPatron{
			PatronID:         "p-2",
			MembershipNumber: "MEM-002",
			FullName:         "Bad Email",
			Email:            "not-an-email",
			Phone:            "555-0100",
			Address:          "10 Engine Way",
			RegisteredAt:     now,
		}, domain.DecideRegisterPatron).
		ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 3: duplicate aggregate registration rejected
	spec.Given(regEv).
		When("p-1", domain.RegisterPatron{
			PatronID:         "p-1",
			MembershipNumber: "MEM-001",
			FullName:         "Ada Lovelace",
			Email:            "ada@example.org",
			Phone:            "555-0100",
			Address:          "10 Engine Way",
			RegisteredAt:     now,
		}, domain.DecideRegisterPatron).
		ThenErrorIs(domain.ErrDuplicatePatron)

	// Rule 6: contact update succeeds on active patron
	spec.Given(regEv).
		When("p-1", domain.UpdatePatronContact{
			PatronID:  "p-1",
			Email:     "ada2@example.org",
			Phone:     "555-0199",
			Address:   "20 Analytical Ave",
			UpdatedAt: now.Add(time.Minute),
		}, domain.DecideUpdatePatronContact).
		Then(events.PatronContactUpdated{
			PatronID:  "p-1",
			Email:     "ada2@example.org",
			Phone:     "555-0199",
			Address:   "20 Analytical Ave",
			UpdatedAt: now.Add(time.Minute),
		})

	// Rule 7: suspend active patron, reject duplicate suspend and blank reason
	suspEv := events.PatronSuspended{
		PatronID:    "p-1",
		Reason:      "lost card",
		SuspendedAt: now.Add(2 * time.Minute),
	}
	spec.Given(regEv).
		When("p-1", domain.SuspendPatron{
			PatronID:    "p-1",
			Reason:      "lost card",
			SuspendedAt: now.Add(2 * time.Minute),
		}, domain.DecideSuspendPatron).
		Then(suspEv)

	spec.Given(regEv, suspEv).
		When("p-1", domain.SuspendPatron{
			PatronID:    "p-1",
			Reason:      "again",
			SuspendedAt: now.Add(3 * time.Minute),
		}, domain.DecideSuspendPatron).
		ThenErrorIs(domain.ErrAlreadySuspended)

	spec.Given(regEv).
		When("p-1", domain.SuspendPatron{
			PatronID:    "p-1",
			Reason:      "   ",
			SuspendedAt: now.Add(2 * time.Minute),
		}, domain.DecideSuspendPatron).
		ThenErrorIs(domain.ErrInvalidPatronInput)

	// Rule 8: reinstate suspended patron, reject reinstating active patron
	spec.Given(regEv, suspEv).
		When("p-1", domain.ReinstatePatron{
			PatronID:     "p-1",
			ReinstatedAt: now.Add(4 * time.Minute),
		}, domain.DecideReinstatePatron).
		Then(events.PatronReinstated{
			PatronID:     "p-1",
			ReinstatedAt: now.Add(4 * time.Minute),
		})

	spec.Given(regEv).
		When("p-1", domain.ReinstatePatron{
			PatronID:     "p-1",
			ReinstatedAt: now.Add(4 * time.Minute),
		}, domain.DecideReinstatePatron).
		ThenErrorIs(domain.ErrNotSuspended)

	// Rule 9: erase clears PII and blocks further updates/suspends/reinstates/erases
	eraseEv := events.PatronErased{PatronID: "p-1", ErasedAt: now.Add(5 * time.Minute)}
	spec.Given(regEv).
		When("p-1", domain.ErasePatron{PatronID: "p-1", ErasedAt: now.Add(5 * time.Minute)}, domain.DecideErasePatron).
		Then(eraseEv)

	spec.Given(regEv, eraseEv).
		When("p-1", domain.UpdatePatronContact{
			PatronID:  "p-1",
			Email:     "new@example.org",
			Phone:     "555-0200",
			Address:   "New Addr",
			UpdatedAt: now.Add(6 * time.Minute),
		}, domain.DecideUpdatePatronContact).
		ThenErrorIs(domain.ErrPatronErased)

	spec.Given(regEv, eraseEv).
		When("p-1", domain.ErasePatron{PatronID: "p-1", ErasedAt: now.Add(6 * time.Minute)}, domain.DecideErasePatron).
		ThenErrorIs(domain.ErrAlreadyErased)

	spec.Given().
		When("missing", domain.ErasePatron{PatronID: "missing", ErasedAt: now}, domain.DecideErasePatron).
		ThenErrorIs(domain.ErrPatronNotFound)
}
