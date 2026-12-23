package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

func TestPatronSuspensionThresholdAndIdempotency(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(24 * time.Hour)
	t2 := t1.Add(24 * time.Hour)
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	suspended := eventsv1.PatronSuspended{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t1}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.When("patron-1", domain.SuspendPatron{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t1}, domain.DecideSuspendPatron).
		ThenErrorIs(domain.ErrPatronNotFound)

	spec.Given(registered).When("patron-1", domain.SuspendPatron{PatronID: "patron-1", LateFeeCount: 1, SuspendedAt: t1}, domain.DecideSuspendPatron).
		ThenNoEvents()

	spec.Given(registered).When("patron-1", domain.SuspendPatron{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t1}, domain.DecideSuspendPatron).
		Then(suspended).
		ThenState(func(s domain.PatronState) {
			if !s.Suspended || !s.SuspendedAt.Equal(t1) || s.SuspensionLateFeeCount != 2 {
				t.Fatalf("unexpected suspended patron state: %+v", s)
			}
		})

	spec.Given(registered, suspended).When("patron-1", domain.SuspendPatron{PatronID: "patron-1", LateFeeCount: 3, SuspendedAt: t2}, domain.DecideSuspendPatron).
		ThenNoEvents()
}

func TestClearPatronSuspensionAndBaseline(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(24 * time.Hour)
	t2 := t1.Add(24 * time.Hour)
	t3 := t2.Add(24 * time.Hour)
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	suspended := eventsv1.PatronSuspended{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t1}
	cleared := eventsv1.PatronSuspensionCleared{PatronID: "patron-1", ClearedAt: t2}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.When("patron-1", domain.ClearPatronSuspension{PatronID: "patron-1", ClearedAt: t2}, domain.DecideClearPatronSuspension).
		ThenErrorIs(domain.ErrPatronNotFound)

	spec.Given(registered).When("patron-1", domain.ClearPatronSuspension{PatronID: "patron-1", ClearedAt: t2}, domain.DecideClearPatronSuspension).
		ThenNoEvents()

	spec.Given(registered, suspended).When("patron-1", domain.ClearPatronSuspension{PatronID: "patron-1", ClearedAt: t2}, domain.DecideClearPatronSuspension).
		Then(cleared).
		ThenState(func(s domain.PatronState) {
			if s.Suspended || !s.SuspendedAt.IsZero() || s.SuspensionLateFeeCount != 0 || !s.SuspensionClearedAt.Equal(t2) {
				t.Fatalf("unexpected cleared patron state: %+v", s)
			}
		})

	spec.Given(registered, suspended, cleared).When("patron-1", domain.ClearPatronSuspension{PatronID: "patron-1", ClearedAt: t3}, domain.DecideClearPatronSuspension).
		ThenNoEvents()

	spec.Given(registered, suspended, cleared).When("patron-1", domain.SuspendPatron{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t3}, domain.DecideSuspendPatron).
		Then(eventsv1.PatronSuspended{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t3}).
		ThenState(func(s domain.PatronState) {
			if !s.Suspended || !s.SuspendedAt.Equal(t3) || !s.SuspensionClearedAt.Equal(t2) {
				t.Fatalf("unexpected re-suspended patron state: %+v", s)
			}
		})
}

func TestPatronSuspensionSurvivesContactErasure(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(24 * time.Hour)
	t2 := t1.Add(24 * time.Hour)
	t3 := t2.Add(24 * time.Hour)
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	suspended := eventsv1.PatronSuspended{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t1}
	erased := eventsv1.PatronContactErased{PatronID: "patron-1", ErasedAt: t2}
	cleared := eventsv1.PatronSuspensionCleared{PatronID: "patron-1", ClearedAt: t3}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)

	spec.Given(registered, suspended, erased).When("patron-1", domain.ClearPatronSuspension{PatronID: "patron-1", ClearedAt: t3}, domain.DecideClearPatronSuspension).
		Then(cleared).
		ThenState(func(s domain.PatronState) {
			if !s.ContactErased || s.Suspended || !s.SuspensionClearedAt.Equal(t3) || s.SuspendedAt.After(t3) {
				t.Fatalf("unexpected state after clearing an erased patron hold: %+v", s)
			}
		})
}

func TestSuspensionWindowAndEligibleLateFeeCount(t *testing.T) {
	triggered := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	windowStart := domain.SuspensionWindowStart(triggered)
	if !windowStart.Equal(triggered.Add(-90 * 24 * time.Hour)) {
		t.Fatalf("unexpected suspension window start: %s", windowStart)
	}

	records := []domain.LateFeeRecord{
		{LoanID: "loan-1", AssessedAt: windowStart},
		{LoanID: "loan-1", AssessedAt: triggered.Add(-time.Hour)},
		{LoanID: "loan-2", AssessedAt: windowStart.Add(-time.Nanosecond)},
		{LoanID: "loan-3", AssessedAt: triggered.Add(time.Nanosecond)},
		{LoanID: "loan-4", AssessedAt: triggered},
		{LoanID: "", AssessedAt: triggered.Add(-time.Minute)},
	}
	if count := domain.CountEligibleLateFees(records, triggered, time.Time{}); count != 2 {
		t.Fatalf("expected 2 eligible distinct loans, got %d", count)
	}

	clearedAt := triggered.Add(-48 * time.Hour)
	baselineRecords := []domain.LateFeeRecord{
		{LoanID: "loan-5", AssessedAt: clearedAt},
		{LoanID: "loan-6", AssessedAt: clearedAt.Add(time.Nanosecond)},
		{LoanID: "loan-7", AssessedAt: windowStart},
	}
	if count := domain.CountEligibleLateFees(baselineRecords, triggered, clearedAt); count != 1 {
		t.Fatalf("expected only late fees strictly after cleared_at to count, got %d", count)
	}
	if !domain.LateFeeCountsTowardSuspension(triggered, triggered, time.Time{}) {
		t.Fatal("late fee at the inclusive window end must count")
	}
	if domain.LateFeeCountsTowardSuspension(clearedAt, triggered, clearedAt) {
		t.Fatal("late fee exactly at cleared_at must not count")
	}
}

func TestPatronSuspensionPolicyDispatchesSuspendPatron(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	assessed := eventsv1.LateFeeAssessed{
		LoanID: "loan-1", PatronID: "patron-1", AmountCents: 100, OverdueDays: 2, AssessedAt: t0,
	}
	policyCmd := domain.PatronSuspensionPolicy(assessed)
	if policyCmd.PatronID != "patron-1" || !policyCmd.SuspendedAt.Equal(t0) {
		t.Fatalf("unexpected suspension policy command: %+v", policyCmd)
	}
	policyCmd.LateFeeCount = 2
	registered := eventsv1.PatronRegistered{
		PatronID: "patron-1", FullName: "Ada", Email: "ada@example.com", Phone: "5550100001", RegisteredAt: t0,
	}
	spec := spectest.For(t, domain.InitialPatron, domain.EvolvePatron)
	spec.Given(registered).When("patron-1", policyCmd, domain.DecideSuspendPatron).
		Then(eventsv1.PatronSuspended{PatronID: "patron-1", LateFeeCount: 2, SuspendedAt: t0})
}
