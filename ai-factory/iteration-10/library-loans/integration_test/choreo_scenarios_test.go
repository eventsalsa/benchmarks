//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/commands"
)

func TestChoreoScenarios(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	due := now.Add(14 * 24 * time.Hour)
	libCtx := withActor(context.Background(), "Librarian")

	t.Run("patron-lifecycle", func(t *testing.T) {
		resetDB(t)
		ctx := choreo.WithFlowKey(libCtx, "patron-register-update-erase")
		pid := newTestID("patron")
		if err := tracedApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
			PatronID: pid, FullName: "Ada", Email: "ada.sc@example.com", Phone: "+1-555-0100", RegisteredAt: now,
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		if err := tracedApp.CommandBus.Dispatch(ctx, commands.UpdatePatronContactV1{
			PatronID: pid, Email: "ada.sc2@example.com", Phone: "+1-555-0101", UpdatedAt: now.Add(time.Minute),
		}); err != nil {
			t.Fatalf("UpdatePatronContact: %v", err)
		}
		if err := tracedApp.CommandBus.Dispatch(ctx, commands.ErasePatronV1{
			PatronID: pid, ErasedAt: now.Add(2 * time.Minute),
		}); err != nil {
			t.Fatalf("ErasePatron: %v", err)
		}

		// Update after erase rejected.
		rejCtx := choreo.WithFlowKey(libCtx, "patron-update-after-erase-rejected")
		err := tracedApp.CommandBus.Dispatch(rejCtx, commands.UpdatePatronContactV1{
			PatronID: pid, Email: "back@example.com", Phone: "+1-555-0200", UpdatedAt: now.Add(3 * time.Minute),
		})
		if !command.IsRejected(err) || !errors.Is(err, public.ErrPatronErased) {
			t.Fatalf("expected ErrPatronErased, got %v", err)
		}

		// Setup existing patron on untraced bus, then exercise duplicate email rejection.
		p2 := newTestID("patron")
		if err := testApp.CommandBus.Dispatch(libCtx, commands.RegisterPatronV1{
			PatronID: p2, FullName: "Grace", Email: "dup@example.com", Phone: "+1-555-0300", RegisteredAt: now,
		}); err != nil {
			t.Fatalf("RegisterPatron p2: %v", err)
		}
		dupCtx := choreo.WithFlowKey(libCtx, "patron-duplicate-email-rejected")
		err = tracedApp.CommandBus.Dispatch(dupCtx, commands.RegisterPatronV1{
			PatronID: newTestID("patron"), FullName: "Other", Email: "dup@example.com", Phone: "+1-555-0301", RegisteredAt: now,
		})
		if !command.IsRejected(err) || !errors.Is(err, public.ErrEmailAlreadyRegistered) {
			t.Fatalf("expected ErrEmailAlreadyRegistered, got %v", err)
		}
	})

	t.Run("empty-target-id-rejected", func(t *testing.T) {
		resetDB(t)
		err := testApp.CommandBus.Dispatch(libCtx, commands.RegisterPatronV1{
			PatronID: "   ", FullName: "Bad", Email: "bad@example.com", Phone: "123", RegisteredAt: now,
		})
		if !command.IsRejected(err) || !errors.Is(err, public.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput rejection for blank patron_id, got %v", err)
		}
		err = testApp.CommandBus.Dispatch(libCtx, commands.RegisterCopyV1{
			CopyID: "", ISBN: "1", Title: "T", Author: "A", RegisteredAt: now,
		})
		if !command.IsRejected(err) || !errors.Is(err, public.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput rejection for blank copy_id, got %v", err)
		}
		err = testApp.CommandBus.Dispatch(libCtx, commands.OpenLoanV1{
			LoanID: "  ", CopyID: "c", PatronID: "p", BorrowedAt: now,
		})
		if !command.IsRejected(err) || !errors.Is(err, public.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput rejection for blank loan_id, got %v", err)
		}
	})

	t.Run("loan-return-outcomes", func(t *testing.T) {
		resetDB(t)
		pid := newTestID("patron")
		if err := testApp.CommandBus.Dispatch(libCtx, commands.RegisterPatronV1{
			PatronID: pid, FullName: "Ada", Email: "loan.sc@example.com", Phone: "+1-555-0100", RegisteredAt: now,
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}

		setupCopy := func(cid string) {
			t.Helper()
			if err := testApp.CommandBus.Dispatch(libCtx, commands.RegisterCopyV1{
				CopyID: cid, ISBN: "978-0", Title: "Book", Author: "Author", RegisteredAt: now,
			}); err != nil {
				t.Fatalf("RegisterCopy: %v", err)
			}
		}

		openCopy := func(flow, cid, lid string) {
			t.Helper()
			ctx := choreo.WithFlowKey(libCtx, flow)
			if err := tracedApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
				LoanID: lid, CopyID: cid, PatronID: pid, BorrowedAt: now, DueAt: &due,
			}); err != nil {
				t.Fatalf("OpenLoan: %v", err)
			}
			if err := testApp.CommandBus.Dispatch(libCtx, domain.MarkCopyBorrowed{
				CopyID: cid, LoanID: lid, BorrowedAt: now,
			}); err != nil {
				t.Fatalf("MarkCopyBorrowed: %v", err)
			}
		}

		// 1. Intact on-time.
		c1, l1 := newTestID("copy"), newTestID("loan")
		ctx1 := choreo.WithFlowKey(libCtx, "loan-return-intact-on-time")
		if err := tracedApp.CommandBus.Dispatch(ctx1, commands.RegisterCopyV1{
			CopyID: c1, ISBN: "978-0", Title: "Book", Author: "Author", RegisteredAt: now,
		}); err != nil {
			t.Fatalf("RegisterCopy c1: %v", err)
		}
		openCopy("loan-return-intact-on-time", c1, l1)
		if err := tracedApp.CommandBus.Dispatch(ctx1, commands.ReturnLoanV1{LoanID: l1, Condition: "intact", ReturnedAt: due}); err != nil {
			t.Fatalf("ReturnLoan intact: %v", err)
		}
		for _, cmd := range domain.LoanReturnPolicy(eventsv1.LoanReturned{LoanID: l1, CopyID: c1, PatronID: pid, DueAt: due, ReturnedAt: due, Condition: "intact", OverdueDays: 0}) {
			if err := testApp.CommandBus.Dispatch(libCtx, cmd); err != nil {
				t.Fatalf("policy %T: %v", cmd, err)
			}
		}

		// 2. Damaged on-time.
		cDam, lDam := newTestID("copy"), newTestID("loan")
		setupCopy(cDam)
		openCopy("loan-return-damaged-on-time", cDam, lDam)
		ctxDam := choreo.WithFlowKey(libCtx, "loan-return-damaged-on-time")
		if err := tracedApp.CommandBus.Dispatch(ctxDam, commands.ReturnLoanV1{LoanID: lDam, Condition: "damaged", ReturnedAt: due}); err != nil {
			t.Fatalf("ReturnLoan damaged on-time: %v", err)
		}
		for _, cmd := range domain.LoanReturnPolicy(eventsv1.LoanReturned{LoanID: lDam, CopyID: cDam, PatronID: pid, DueAt: due, ReturnedAt: due, Condition: "damaged", OverdueDays: 0}) {
			if err := testApp.CommandBus.Dispatch(libCtx, cmd); err != nil {
				t.Fatalf("policy %T: %v", cmd, err)
			}
		}

		// 3. Intact overdue.
		cOvd, lOvd := newTestID("copy"), newTestID("loan")
		setupCopy(cOvd)
		openCopy("loan-return-intact-overdue", cOvd, lOvd)
		ctxOvd := choreo.WithFlowKey(libCtx, "loan-return-intact-overdue")
		lateOvd := due.Add(time.Hour)
		if err := tracedApp.CommandBus.Dispatch(ctxOvd, commands.ReturnLoanV1{LoanID: lOvd, Condition: "intact", ReturnedAt: lateOvd}); err != nil {
			t.Fatalf("ReturnLoan intact overdue: %v", err)
		}
		for _, cmd := range domain.LoanReturnPolicy(eventsv1.LoanReturned{LoanID: lOvd, CopyID: cOvd, PatronID: pid, DueAt: due, ReturnedAt: lateOvd, Condition: "intact", OverdueDays: 1}) {
			if err := testApp.CommandBus.Dispatch(libCtx, cmd); err != nil {
				t.Fatalf("policy %T: %v", cmd, err)
			}
		}

		// 4. Damaged + overdue + pay fee.
		c2, l2 := newTestID("copy"), newTestID("loan")
		setupCopy(c2)
		openCopy("loan-return-damaged-and-overdue", c2, l2)
		ctx2 := choreo.WithFlowKey(libCtx, "loan-return-damaged-and-overdue")
		late := due.Add(25 * time.Hour)
		if err := tracedApp.CommandBus.Dispatch(ctx2, commands.ReturnLoanV1{LoanID: l2, Condition: "damaged", ReturnedAt: late}); err != nil {
			t.Fatalf("ReturnLoan damaged+overdue: %v", err)
		}
		for _, cmd := range domain.LoanReturnPolicy(eventsv1.LoanReturned{LoanID: l2, CopyID: c2, PatronID: pid, DueAt: due, ReturnedAt: late, Condition: "damaged", OverdueDays: 2}) {
			if err := testApp.CommandBus.Dispatch(libCtx, cmd); err != nil {
				t.Fatalf("policy %T: %v", cmd, err)
			}
		}
		if err := tracedApp.CommandBus.Dispatch(ctx2, commands.PayLateFeeV1{LateFeeID: domain.DeterministicID("late_fee", l2), PaidAt: late.Add(time.Hour)}); err != nil {
			t.Fatalf("PayLateFee: %v", err)
		}

		// 5. Rejections.
		if err := tracedApp.CommandBus.Dispatch(choreo.WithFlowKey(libCtx, "loan-return-already-returned-rejected"), commands.ReturnLoanV1{LoanID: l1, Condition: "intact", ReturnedAt: due}); !command.IsRejected(err) {
			t.Fatalf("expected rejection returning already returned loan, got %v", err)
		}
		if err := tracedApp.CommandBus.Dispatch(choreo.WithFlowKey(libCtx, "open-loan-unavailable-copy-rejected"), commands.OpenLoanV1{LoanID: newTestID("loan"), CopyID: c2, PatronID: pid, BorrowedAt: late}); !command.IsRejected(err) {
			t.Fatalf("expected rejection opening loan on quarantined copy, got %v", err)
		}

		// 6. Wave 2 suspension scenarios.
		cSusp, lSusp := newTestID("copy"), newTestID("loan")
		setupCopy(cSusp)
		openCopy("patron-suspended-after-repeated-late-fees", cSusp, lSusp)
		ctxSusp := choreo.WithFlowKey(libCtx, "patron-suspended-after-repeated-late-fees")
		if err := tracedApp.CommandBus.Dispatch(ctxSusp, commands.ReturnLoanV1{LoanID: lSusp, Condition: "intact", ReturnedAt: late}); err != nil {
			t.Fatalf("ReturnLoan susp: %v", err)
		}
		for _, cmd := range domain.LoanReturnPolicy(eventsv1.LoanReturned{LoanID: lSusp, CopyID: cSusp, PatronID: pid, DueAt: due, ReturnedAt: late, Condition: "intact", OverdueDays: 2}) {
			if err := testApp.CommandBus.Dispatch(libCtx, cmd); err != nil {
				t.Fatalf("policy %T: %v", cmd, err)
			}
		}
		if err := testApp.CommandBus.Dispatch(libCtx, domain.SuspendPatron{
			PatronID: pid, Reason: domain.SuspensionReasonRepeatedLateFees, LateFeeCount: 2, SuspendedAt: late,
		}); err != nil {
			t.Fatalf("SuspendPatron: %v", err)
		}
		if err := tracedApp.CommandBus.Dispatch(choreo.WithFlowKey(libCtx, "open-loan-suspended-patron-rejected"), commands.OpenLoanV1{LoanID: newTestID("loan"), CopyID: cSusp, PatronID: pid, BorrowedAt: late}); !command.IsRejected(err) || !errors.Is(err, public.ErrPatronSuspended) {
			t.Fatalf("expected ErrPatronSuspended, got %v", err)
		}
		if err := tracedApp.CommandBus.Dispatch(choreo.WithFlowKey(libCtx, "patron-suspension-lifted"), commands.LiftPatronSuspensionV1{PatronID: pid, LiftedAt: late.Add(time.Hour)}); err != nil {
			t.Fatalf("LiftPatronSuspension: %v", err)
		}
	})
}
