//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"library-loans/internal/lending/domain"
	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/commands"
	"library-loans/internal/lending/public/queries"
)

func TestPatronSuspensionLifecycleAndLiftReset(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	patronID := newTestID("patron")
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID: patronID, FullName: "Alan Turing", Email: "alan@example.com", Phone: "+1-555-0100", RegisteredAt: base,
	}); err != nil {
		t.Fatalf("RegisterPatron: %v", err)
	}

	// Open an active loan that stays open to verify returns remain allowed while suspended.
	openCopy := newTestID("copy")
	openLoan := newTestID("loan")
	due := base.Add(14 * 24 * time.Hour)
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterCopyV1{CopyID: openCopy, ISBN: "1", Title: "Stay", Author: "A", RegisteredAt: base}); err != nil {
		t.Fatalf("RegisterCopy: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{LoanID: openLoan, CopyID: openCopy, PatronID: patronID, BorrowedAt: base, DueAt: &due}); err != nil {
		t.Fatalf("OpenLoan: %v", err)
	}

	assessFee := func(label string, at time.Time) string {
		t.Helper()
		cid := newTestID("copy-" + label)
		lid := newTestID("loan-" + label)
		if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterCopyV1{CopyID: cid, ISBN: "978-0", Title: label, Author: "A", RegisteredAt: base}); err != nil {
			t.Fatalf("RegisterCopy %s: %v", label, err)
		}
		if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{LoanID: lid, CopyID: cid, PatronID: patronID, BorrowedAt: base, DueAt: &due}); err != nil {
			t.Fatalf("OpenLoan %s: %v", label, err)
		}
		if err := testApp.CommandBus.Dispatch(ctx, commands.ReturnLoanV1{LoanID: lid, Condition: "intact", ReturnedAt: at}); err != nil {
			t.Fatalf("ReturnLoan %s: %v", label, err)
		}
		feeID := domain.DeterministicID("late_fee", lid)
		if err := testApp.CommandBus.Dispatch(ctx, domain.AssessLateFee{
			LateFeeID: feeID, LoanID: lid, PatronID: patronID, OverdueDays: 1, AmountCents: 50, AssessedAt: at,
		}); err != nil {
			t.Fatalf("AssessLateFee %s: %v", label, err)
		}
		return feeID
	}

	countSinceLift := func() int64 {
		t.Helper()
		var n int64
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM late_fees lf
			JOIN patrons p ON p.patron_id = lf.patron_id
			WHERE lf.patron_id = $1
			  AND lf.assessed_seq > p.suspension_lifted_after_seq`, patronID).Scan(&n); err != nil {
			t.Fatalf("count late fees: %v", err)
		}
		return n
	}

	// 1st late fee (paid): count = 1, patron remains active.
	fee1 := assessFee("f1", due.Add(time.Hour))
	if err := testApp.CommandBus.Dispatch(ctx, commands.PayLateFeeV1{LateFeeID: fee1, PaidAt: due.Add(2 * time.Hour)}); err != nil {
		t.Fatalf("PayLateFee fee1: %v", err)
	}
	if n := countSinceLift(); n != 1 {
		t.Fatalf("expected count=1 after 1st fee, got %d", n)
	}

	// 2nd late fee: count = 2 (paid fee still counts!), suspend patron.
	t2 := due.Add(3 * time.Hour)
	assessFee("f2", t2)
	if n := countSinceLift(); n != 2 {
		t.Fatalf("expected count=2 after 2nd fee, got %d", n)
	}
	if err := testApp.CommandBus.Dispatch(ctx, domain.SuspendPatron{
		PatronID: patronID, Reason: domain.SuspensionReasonRepeatedLateFees, LateFeeCount: 2, SuspendedAt: t2,
	}); err != nil {
		t.Fatalf("SuspendPatron: %v", err)
	}

	// Verify suspended patron cannot open new loan.
	extraCopy := newTestID("copy-extra")
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterCopyV1{CopyID: extraCopy, ISBN: "2", Title: "Blocked", Author: "A", RegisteredAt: base}); err != nil {
		t.Fatalf("RegisterCopy extra: %v", err)
	}
	err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{LoanID: newTestID("loan-blocked"), CopyID: extraCopy, PatronID: patronID, BorrowedAt: t2})
	if !command.IsRejected(err) || !errors.Is(err, public.ErrPatronSuspended) {
		t.Fatalf("expected ErrPatronSuspended, got %v", err)
	}

	// Returning an active loan & updating contact remain allowed while suspended.
	if err := testApp.CommandBus.Dispatch(ctx, commands.UpdatePatronContactV1{
		PatronID: patronID, Email: "alan.susp@example.com", Phone: "+1-555-0199", UpdatedAt: t2.Add(time.Minute),
	}); err != nil {
		t.Fatalf("UpdatePatronContact while suspended failed: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.ReturnLoanV1{
		LoanID: openLoan, Condition: "intact", ReturnedAt: t2.Add(time.Minute),
	}); err != nil {
		t.Fatalf("ReturnLoan while suspended failed: %v", err)
	}

	// Lift suspension: resets late-fee count window to suspension_lifted_at.
	liftedAt := t2.Add(time.Hour)
	if err := testApp.CommandBus.Dispatch(ctx, commands.LiftPatronSuspensionV1{
		PatronID: patronID, LiftedAt: liftedAt,
	}); err != nil {
		t.Fatalf("LiftPatronSuspension: %v", err)
	}
	view, err := query.Execute[queries.PatronView](ctx, testApp.QueryBus, queries.GetPatronV1{PatronID: patronID})
	if err != nil {
		t.Fatalf("GetPatron after lift: %v", err)
	}
	if view.Status != "active" || view.SuspensionReason != "" || view.SuspensionLiftedAt == nil {
		t.Fatalf("unexpected patron view after lift: %+v", view)
	}
	if n := countSinceLift(); n != 0 {
		t.Fatalf("expected count=0 immediately after lift, got %d", n)
	}

	// 1st fee AFTER lift with BACKDATED returned_at -> count = 1 (clock-independent!).
	assessFee("f3", base.Add(-24*time.Hour))
	if n := countSinceLift(); n != 1 {
		t.Fatalf("expected count=1 after 1st backdated post-lift fee, got %d", n)
	}

	// 2nd fee AFTER lift with BACKDATED returned_at -> count = 2 -> eligible to suspend again.
	assessFee("f4", base.Add(-48*time.Hour))
	if n := countSinceLift(); n != 2 {
		t.Fatalf("expected count=2 after 2nd backdated post-lift fee, got %d", n)
	}
}
