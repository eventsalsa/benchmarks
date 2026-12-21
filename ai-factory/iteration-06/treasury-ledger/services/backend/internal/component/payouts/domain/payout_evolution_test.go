package domain

import (
	"testing"

	"eventsalsa.dev/spectest"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

func TestPayoutWave2_CostCenterDefaultsAndTrimming(t *testing.T) {
	cases := []struct {
		name       string
		costCenter string
		want       string
	}{
		{"omitted defaults GENERAL", "", "GENERAL"},
		{"blank defaults GENERAL", "   ", "GENERAL"},
		{"custom is trimmed", "  FIN-OPS  ", "FIN-OPS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := validQueue()
			cmd.CostCenter = tc.costCenter
			want := queuedEvent()
			want.CostCenter = tc.want
			spectest.For(t, Initial, Evolve).
				When("payout-exp-1", cmd, DecideQueuePayout).
				Then(want)
		})
	}
}

func TestPayoutWave2_PolicyDefaultsCostCenter(t *testing.T) {
	policy := ExpenseApprovedPayoutPolicy{}
	cmd := policy.Decide(ExpenseApprovedContract{
		ExpenseID:   "exp-9",
		EmployeeID:  "emp-1",
		ApproverID:  "mgr-1",
		AmountCents: 1500,
		Currency:    "USD",
		ApprovedAt:  "2026-02-01T09:00:00Z",
	}, "2026-02-01T09:00:01Z")
	if cmd.CostCenter != "GENERAL" {
		t.Fatalf("policy cost center = %q, want GENERAL", cmd.CostCenter)
	}
}

func TestPayoutWave2_RetryPreservesCostCenter(t *testing.T) {
	queued := queuedEvent()
	queued.CostCenter = "FIN-OPS"
	spectest.For(t, Initial, Evolve).
		Given(queued, failedEvent()).
		When("payout-exp-1", validRetry(), DecideRetryPayout).
		Then(eventsv2.PayoutQueued{
			PayoutID:    "payout-exp-1",
			ExpenseID:   "exp-1",
			EmployeeID:  "emp-1",
			AmountCents: 12500,
			Currency:    "USD",
			CostCenter:  "FIN-OPS",
			QueuedAt:    "2026-01-02T00:00:00Z",
		})

	legacyQueued := eventsv1.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "USD",
		QueuedAt:    "2026-01-01T12:00:00Z",
	}
	spectest.For(t, Initial, Evolve).
		Given(legacyQueued, failedEvent()).
		When("payout-exp-1", validRetry(), DecideRetryPayout).
		Then(eventsv2.PayoutQueued{
			PayoutID:    "payout-exp-1",
			ExpenseID:   "exp-1",
			EmployeeID:  "emp-1",
			AmountCents: 12500,
			Currency:    "USD",
			CostCenter:  "GENERAL",
			QueuedAt:    "2026-01-02T00:00:00Z",
		})
}

func TestPayoutWave2_V1UpcastAndEvolveCompatibility(t *testing.T) {
	v1 := eventsv1.PayoutQueued{
		PayoutID:    "payout-exp-1",
		ExpenseID:   "exp-1",
		EmployeeID:  "emp-1",
		AmountCents: 12500,
		Currency:    "",
		QueuedAt:    "2026-01-01T12:00:00Z",
	}
	upcasted := eventsv2.PayoutQueued{}.UpcastFrom(v1)
	if upcasted.Currency != "USD" || upcasted.CostCenter != "GENERAL" {
		t.Fatalf("upcast defaults = currency %q cost_center %q, want USD/GENERAL",
			upcasted.Currency, upcasted.CostCenter)
	}
	eur := v1
	eur.Currency = "EUR"
	if got := (eventsv2.PayoutQueued{}).UpcastFrom(eur); got.Currency != "EUR" {
		t.Fatalf("upcast EUR currency = %q, want EUR", got.Currency)
	}

	state := Evolve(Initial("payout-exp-1"), v1)
	if state.Status != StatusQueued || state.CostCenter != "GENERAL" || state.Currency != "USD" {
		t.Fatalf("v1 replay state = %#v, want Queued GENERAL USD", state)
	}

	v2 := queuedEvent()
	v2.CostCenter = "FIN-OPS"
	state = Evolve(Initial("payout-exp-1"), v2)
	if state.CostCenter != "FIN-OPS" || state.Currency != "USD" {
		t.Fatalf("v2 replay state = %#v, want FIN-OPS USD", state)
	}
}
