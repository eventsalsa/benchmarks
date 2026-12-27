//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"

	auditdomain "github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditqryv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogcmdv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqryv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	finesdomain "github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	finescmdv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	finespubv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	finesqryv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	loanscmdv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/commands/v1"
	loansqryv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/queries/v1"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	patronscmdv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqryv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

func strPtr(s string) *string { return &s }

func setupPatronAndCopy(t *testing.T, e *testEnv, email string, at ...time.Time) (patronID, copyID string) {
	t.Helper()
	ctx := context.Background()
	patronID = uuid.NewString()
	copyID = uuid.NewString()
	now := time.Now().UTC()
	if len(at) > 0 {
		now = at[0]
	}

	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: patronID, FullName: "Setup Patron", Email: email, RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("setup register patron: %v", err)
	}
	if err := e.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
		CopyId: copyID, Isbn: "978-0134190440", Title: "Go Book", Author: "D&K", Branch: "central", RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatalf("setup register copy: %v", err)
	}
	e.drain(t)
	return patronID, copyID
}

func setupActiveLoan(t *testing.T, e *testEnv, email string, checkedOutAt time.Time) (patronID, copyID, loanID string) {
	t.Helper()
	patronID, copyID = setupPatronAndCopy(t, e, email, checkedOutAt.Add(-time.Minute))
	loanID = uuid.NewString()
	if err := e.loansCmd.Dispatch(context.Background(), &loanscmdv1.CheckoutCopy{
		LoanId: loanID, PatronId: patronID, CopyId: copyID, CheckedOutAt: timestamppb.New(checkedOutAt),
	}); err != nil {
		t.Fatalf("setup checkout: %v", err)
	}
	e.drain(t)
	return patronID, copyID, loanID
}

func TestChoreographyScenarios(t *testing.T) {
	rec, err := choreo.NewRecorder()
	if err != nil {
		t.Fatalf("new recorder: %v", err)
	}
	setup := newTestEnv(t, nil)
	traced := newTestEnv(t, rec)
	baseTime := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	libCtx := func(slug string) context.Context {
		return choreo.WithFlowKey(withActor(context.Background(), "Librarian"), slug)
	}
	mgrCtx := func(slug string) context.Context {
		return choreo.WithFlowKey(withActor(context.Background(), "Manager"), slug)
	}

	// 1. patrons: patron-lifecycle
	t.Run("patron-lifecycle", func(t *testing.T) {
		ctx := libCtx("patron-lifecycle")
		pid := uuid.NewString()
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
			PatronId: pid, FullName: "Grace Hopper", Email: "grace-" + pid + "@example.com",
			Phone: strPtr("555-0199"), Address: strPtr("1 Navy Way"), RegisteredAt: timestamppb.New(baseTime),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.UpdatePatronContact{
			PatronId: pid, FullName: "Grace M. Hopper", Email: "grace-u-" + pid + "@example.com",
			UpdatedAt: timestamppb.New(baseTime.Add(time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.SuspendPatron{
			PatronId: pid, Reason: "policy hold", SuspendedAt: timestamppb.New(baseTime.Add(2 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(mgrCtx("patron-lifecycle"), &patronscmdv1.ReinstatePatron{
			PatronId: pid, ReinstatedAt: timestamppb.New(baseTime.Add(3 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.ErasePatronData{
			PatronId: pid, ErasedAt: timestamppb.New(baseTime.Add(4 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 2. patrons: patron-duplicate-email-rejected
	t.Run("patron-duplicate-email-rejected", func(t *testing.T) {
		dupEmail := "dup-" + uuid.NewString() + "@example.com"
		setupPatronAndCopy(t, setup, dupEmail)
		ctx := libCtx("patron-duplicate-email-rejected")
		err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
			PatronId: uuid.NewString(), FullName: "Duplicate", Email: strings.ToUpper(dupEmail), RegisteredAt: timestamppb.New(baseTime),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection for duplicate email, got %v", err)
		}
	})

	// 3. patrons: patron-erased-update-rejected
	t.Run("patron-erased-update-rejected", func(t *testing.T) {
		pid, _ := setupPatronAndCopy(t, setup, "erase-upd-"+uuid.NewString()+"@example.com")
		if err := setup.patronsCmd.Dispatch(context.Background(), &patronscmdv1.ErasePatronData{
			PatronId: pid, ErasedAt: timestamppb.New(baseTime.Add(time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		setup.drain(t)
		ctx := libCtx("patron-erased-update-rejected")
		err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.UpdatePatronContact{
			PatronId: pid, FullName: "Nope", Email: "nope-" + uuid.NewString() + "@example.com", UpdatedAt: timestamppb.New(baseTime.Add(2 * time.Minute)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection updating erased patron, got %v", err)
		}
	})

	// 4. catalog: catalog-copy-lifecycle
	t.Run("catalog-copy-lifecycle", func(t *testing.T) {
		ctx := libCtx("catalog-copy-lifecycle")
		cid := uuid.NewString()
		if err := traced.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
			CopyId: cid, Isbn: "978-0201633610", Title: "Design Patterns", Author: "GoF", Branch: "north", RegisteredAt: timestamppb.New(baseTime),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.catalogCmd.Dispatch(ctx, &catalogcmdv1.RetireCopy{
			CopyId: cid, Reason: "damaged beyond repair", OccurredAt: timestamppb.New(baseTime.Add(time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 5. catalog: catalog-release-quarantined-copy
	t.Run("catalog-release-quarantined-copy", func(t *testing.T) {
		_, cid, lid := setupActiveLoan(t, setup, "quar-"+uuid.NewString()+"@example.com", baseTime)
		if err := setup.loansCmd.Dispatch(context.Background(), &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: true, ReturnedAt: timestamppb.New(baseTime.Add(24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		setup.drain(t)

		ctx := libCtx("catalog-release-quarantined-copy")
		if err := traced.catalogCmd.Dispatch(ctx, &catalogcmdv1.ReleaseCopyFromQuarantine{
			CopyId: cid, OccurredAt: timestamppb.New(baseTime.Add(48 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 6. catalog: catalog-retire-checked-out-rejected
	t.Run("catalog-retire-checked-out-rejected", func(t *testing.T) {
		_, cid, _ := setupActiveLoan(t, setup, "retire-out-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("catalog-retire-checked-out-rejected")
		err := traced.catalogCmd.Dispatch(ctx, &catalogcmdv1.RetireCopy{
			CopyId: cid, Reason: "attempt", OccurredAt: timestamppb.New(baseTime.Add(time.Hour)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection retiring checked-out copy, got %v", err)
		}
	})

	// 7. journeys: checkout-copy-happy-path
	t.Run("checkout-copy-happy-path", func(t *testing.T) {
		pid, cid := setupPatronAndCopy(t, setup, "co-happy-"+uuid.NewString()+"@example.com", baseTime.Add(-time.Minute))
		ctx := libCtx("checkout-copy-happy-path")
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: pid, CopyId: cid, CheckedOutAt: timestamppb.New(baseTime),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 8. journeys: checkout-rejected-ineligible-or-unavailable
	t.Run("checkout-rejected-ineligible-or-unavailable", func(t *testing.T) {
		ctx := libCtx("checkout-rejected-ineligible-or-unavailable")
		err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: uuid.NewString(), CopyId: uuid.NewString(), CheckedOutAt: timestamppb.New(baseTime),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection for unknown patron checkout, got %v", err)
		}
	})

	// 9. journeys: return-intact-on-time
	t.Run("return-intact-on-time", func(t *testing.T) {
		_, cid, lid := setupActiveLoan(t, setup, "ret-intact-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("return-intact-on-time")
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: false, ReturnedAt: timestamppb.New(baseTime.Add(5 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)

		copyView, err := query.Execute[*catalogqryv1.CopyView](context.Background(), setup.catalogQry, &catalogqryv1.GetCopy{CopyId: cid})
		if err != nil || copyView.GetStatus() != "available" {
			t.Fatalf("expected copy available, got %+v err=%v", copyView, err)
		}
		aud, err := query.Execute[*auditqryv1.ListAuditRecordsResponse](context.Background(), setup.auditQry, &auditqryv1.ListAuditRecords{LoanId: &lid, Action: strPtr("copy_returned")})
		if err != nil || len(aud.GetRecords()) != 1 {
			t.Fatalf("expected 1 return audit record, got %d err=%v", len(aud.GetRecords()), err)
		}
	})

	// 10. journeys: return-damaged-on-time
	t.Run("return-damaged-on-time", func(t *testing.T) {
		_, cid, lid := setupActiveLoan(t, setup, "ret-dmg-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("return-damaged-on-time")
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: true, ReturnedAt: timestamppb.New(baseTime.Add(3 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)

		copyView, err := query.Execute[*catalogqryv1.CopyView](context.Background(), setup.catalogQry, &catalogqryv1.GetCopy{CopyId: cid})
		if err != nil || copyView.GetStatus() != "quarantined" {
			t.Fatalf("expected copy quarantined, got %+v err=%v", copyView, err)
		}
	})

	// 11. journeys: return-intact-overdue
	var overdueFineID string
	t.Run("return-intact-overdue", func(t *testing.T) {
		pid, cid, lid := setupActiveLoan(t, setup, "ret-ovd-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("return-intact-overdue")
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: false, ReturnedAt: timestamppb.New(baseTime.Add(17 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)

		copyView, err := query.Execute[*catalogqryv1.CopyView](context.Background(), setup.catalogQry, &catalogqryv1.GetCopy{CopyId: cid})
		if err != nil || copyView.GetStatus() != "available" {
			t.Fatalf("expected copy available, got %+v err=%v", copyView, err)
		}
		finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](context.Background(), setup.finesQry, &finesqryv1.ListPatronFines{PatronId: pid})
		if err != nil || len(finesResp.GetFines()) != 1 || finesResp.GetFines()[0].GetAmountCents() != 300 {
			t.Fatalf("expected 1 fine of 300 cents, got %+v err=%v", finesResp, err)
		}
		overdueFineID = finesResp.GetFines()[0].GetFineId()
	})

	// 12. journeys: return-damaged-and-overdue
	var waiveFineID string
	t.Run("return-damaged-and-overdue", func(t *testing.T) {
		pid, cid, lid := setupActiveLoan(t, setup, "ret-both-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("return-damaged-and-overdue")
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: true, ReturnedAt: timestamppb.New(baseTime.Add(19 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)

		copyView, err := query.Execute[*catalogqryv1.CopyView](context.Background(), setup.catalogQry, &catalogqryv1.GetCopy{CopyId: cid})
		if err != nil || copyView.GetStatus() != "quarantined" {
			t.Fatalf("expected copy quarantined, got %+v err=%v", copyView, err)
		}
		finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](context.Background(), setup.finesQry, &finesqryv1.ListPatronFines{PatronId: pid})
		if err != nil || len(finesResp.GetFines()) != 1 || finesResp.GetFines()[0].GetAmountCents() != 500 {
			t.Fatalf("expected 1 fine of 500 cents, got %+v err=%v", finesResp, err)
		}
		aud, err := query.Execute[*auditqryv1.ListAuditRecordsResponse](context.Background(), setup.auditQry, &auditqryv1.ListAuditRecords{LoanId: &lid, Action: strPtr("copy_returned")})
		if err != nil || len(aud.GetRecords()) != 1 {
			t.Fatalf("expected 1 return audit record, got %d err=%v", len(aud.GetRecords()), err)
		}
		waiveFineID = finesResp.GetFines()[0].GetFineId()
	})

	// 13. fines: fine-paid
	t.Run("fine-paid", func(t *testing.T) {
		ctx := libCtx("fine-paid")
		if err := traced.finesCmd.Dispatch(ctx, &finescmdv1.PayFine{
			FineId: overdueFineID, PaidAt: timestamppb.New(baseTime.Add(20 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
	})

	// 14. fines: fine-waived-by-manager
	t.Run("fine-waived-by-manager", func(t *testing.T) {
		ctx := mgrCtx("fine-waived-by-manager")
		if err := traced.finesCmd.Dispatch(ctx, &finescmdv1.WaiveFine{
			FineId: waiveFineID, Reason: "first-time courtesy", WaivedAt: timestamppb.New(baseTime.Add(20 * time.Hour * 24)),
		}); err != nil {
			t.Fatal(err)
		}
	})

	// 15. fines: fine-pay-non-open-rejected
	t.Run("fine-pay-non-open-rejected", func(t *testing.T) {
		ctx := libCtx("fine-pay-non-open-rejected")
		err := traced.finesCmd.Dispatch(ctx, &finescmdv1.PayFine{
			FineId: overdueFineID, PaidAt: timestamppb.New(baseTime.Add(21 * 24 * time.Hour)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection paying already-paid fine, got %v", err)
		}
	})

	// 16. fines: fine-paid-by-manager
	t.Run("fine-paid-by-manager", func(t *testing.T) {
		pid, _, lid := setupActiveLoan(t, setup, "fine-mgr-pay-"+uuid.NewString()+"@example.com", baseTime)
		if err := setup.loansCmd.Dispatch(context.Background(), &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: false, ReturnedAt: timestamppb.New(baseTime.Add(16 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		setup.drain(t)
		finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](context.Background(), setup.finesQry, &finesqryv1.ListPatronFines{PatronId: pid})
		if err != nil || len(finesResp.GetFines()) != 1 {
			t.Fatalf("expected 1 fine, got %+v err=%v", finesResp, err)
		}
		ctx := mgrCtx("fine-paid-by-manager")
		if err := traced.finesCmd.Dispatch(ctx, &finescmdv1.PayFine{
			FineId: finesResp.GetFines()[0].GetFineId(), PaidAt: timestamppb.New(baseTime.Add(17 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
	})

	// 17. patrons: patron-suspension-overridden-by-manager
	t.Run("patron-suspension-overridden-by-manager", func(t *testing.T) {
		pid, _ := setupPatronAndCopy(t, setup, "override-"+uuid.NewString()+"@example.com", baseTime)
		if err := traced.patronsCmd.Dispatch(libCtx("patron-suspension-overridden-by-manager"), &patronscmdv1.SuspendPatron{
			PatronId: pid, Reason: "policy hold", SuspendedAt: timestamppb.New(baseTime.Add(time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(mgrCtx("patron-suspension-overridden-by-manager"), &patronscmdv1.OverrideSuspension{
			PatronId: pid, Reason: "payment plan agreed", OverriddenBy: "mgr-1", OverriddenAt: timestamppb.New(baseTime.Add(2 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 18. patrons: patron-override-blank-reason-rejected
	t.Run("patron-override-blank-reason-rejected", func(t *testing.T) {
		pid, _ := setupPatronAndCopy(t, setup, "override-blank-"+uuid.NewString()+"@example.com", baseTime)
		if err := setup.patronsCmd.Dispatch(context.Background(), &patronscmdv1.SuspendPatron{
			PatronId: pid, Reason: "hold", SuspendedAt: timestamppb.New(baseTime.Add(time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		setup.drain(t)
		err := traced.patronsCmd.Dispatch(mgrCtx("patron-override-blank-reason-rejected"), &patronscmdv1.OverrideSuspension{
			PatronId: pid, Reason: "   ", OverriddenBy: "mgr-1", OverriddenAt: timestamppb.New(baseTime.Add(2 * time.Minute)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejection for blank override reason, got %v", err)
		}
	})

	// 19. patrons: patron-manager-lifecycle
	t.Run("patron-manager-lifecycle", func(t *testing.T) {
		ctx := mgrCtx("patron-manager-lifecycle")
		pid := uuid.NewString()
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
			PatronId: pid, FullName: "Manager Lifecycle", Email: "mgr-lc-" + pid + "@example.com",
			RegisteredAt: timestamppb.New(baseTime),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.UpdatePatronContact{
			PatronId: pid, FullName: "Manager Lifecycle Updated", Email: "mgr-lc-u-" + pid + "@example.com",
			UpdatedAt: timestamppb.New(baseTime.Add(time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.SuspendPatron{
			PatronId: pid, Reason: "review", SuspendedAt: timestamppb.New(baseTime.Add(2 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.OverrideSuspension{
			PatronId: pid, Reason: "manager override", OverriddenBy: "mgr-1", OverriddenAt: timestamppb.New(baseTime.Add(3 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		if err := traced.patronsCmd.Dispatch(ctx, &patronscmdv1.ErasePatronData{
			PatronId: pid, ErasedAt: timestamppb.New(baseTime.Add(4 * time.Minute)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
	})

	// 20. journeys: return-triggers-unpaid-fine-auto-suspension
	t.Run("return-triggers-unpaid-fine-auto-suspension", func(t *testing.T) {
		pid, _, lid := setupActiveLoan(t, setup, "auto-susp-"+uuid.NewString()+"@example.com", baseTime)
		ctx := libCtx("return-triggers-unpaid-fine-auto-suspension")
		// Return 10 days overdue (24 days after checkout) -> $10.00 (1000 cents) -> auto-suspend!
		if err := traced.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{
			LoanId: lid, Damaged: false, ReturnedAt: timestamppb.New(baseTime.Add(24 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		traced.drain(t)
		prof, err := query.Execute[*patronsqryv1.PatronProfile](context.Background(), setup.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "suspended" {
			t.Fatalf("expected patron auto-suspended, got %+v err=%v", prof, err)
		}
	})

	writeTraceIfRequested(t, rec)
}

func TestSchemaIsolation_EnforcesNOINHERITAndCrossSchemaDenial(t *testing.T) {
	ctx := context.Background()

	// Unscoped app_ro MUST fail to read patrons.patron_profiles.
	var n int
	if err := sharedROPool.QueryRow(ctx, `SELECT COUNT(*) FROM patrons.patron_profiles`).Scan(&n); err == nil {
		t.Fatal("expected unscoped app_ro query to fail due to NOINHERIT")
	}

	// Scoped as loans_ro MUST fail to read patrons.patron_profiles.
	loansRO, err := schemaiso.NewRoleScopedPool(sharedROPool, "loans_ro")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := loansRO.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if qErr := tx.QueryRow(ctx, `SELECT COUNT(*) FROM patrons.patron_profiles`).Scan(&n); qErr == nil {
		t.Fatal("expected loans_ro query against patrons schema to be denied")
	}
}

func TestEncryption_CanarySecrecyAndCryptoShredding(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	pid := uuid.NewString()
	emailCanary := "CANARY-EMAIL-" + uuid.NewString() + "@secret.example"
	phoneCanary := "CANARY-PHONE-555-9999"
	addrCanary := "CANARY-ADDR-42-SECRET-LN"

	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: pid, FullName: "Canary User", Email: emailCanary,
		Phone: &phoneCanary, Address: &addrCanary, RegisteredAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		t.Fatal(err)
	}
	e.drain(t)

	// Verify authorized read decrypts accurately.
	prof, err := query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
	if err != nil {
		t.Fatal(err)
	}
	if prof.GetEmail() != strings.ToLower(emailCanary) || prof.GetPhone() != phoneCanary || prof.GetAddress() != addrCanary {
		t.Fatalf("decrypted profile mismatch: %+v", prof)
	}

	// Scan raw DB rows (including decoded BYTEA columns) for plaintext canary leakage.
	for _, q := range []string{
		"SELECT row_to_json(t)::text FROM patrons.patrons t",
		"SELECT COALESCE(encode(email_ciphertext,'escape'),'') || COALESCE(encode(phone_ciphertext,'escape'),'') || COALESCE(encode(address_ciphertext,'escape'),'') || COALESCE(email_bidx,'') FROM patrons.patrons",
		"SELECT COALESCE(encode(email_ciphertext,'escape'),'') || COALESCE(encode(phone_ciphertext,'escape'),'') || COALESCE(encode(address_ciphertext,'escape'),'') FROM patrons.patron_profiles",
		"SELECT COALESCE(encode(payload,'escape'),'') || COALESCE(metadata::text,'') FROM patrons.outbox",
		"SELECT encode(encrypted_dek,'escape') FROM patrons.encryption_keys",
	} {
		rows, qErr := sharedAdminPool.Query(ctx, q)
		if qErr != nil {
			t.Fatal(qErr)
		}
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			for _, canary := range []string{emailCanary, strings.ToLower(emailCanary), phoneCanary, addrCanary} {
				if bytes.Contains([]byte(raw), []byte(canary)) {
					rows.Close()
					t.Fatalf("plaintext canary %q leaked in query %s!", canary, q)
				}
			}
		}
		rows.Close()
	}

	// Erase patron data -> DEK destroyed, email_bidx cleared, read returns redacted empty contacts.
	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.ErasePatronData{
		PatronId: pid, ErasedAt: timestamppb.New(time.Now().UTC()),
	}); err != nil {
		t.Fatal(err)
	}
	erased, err := query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
	if err != nil {
		t.Fatalf("expected erased patron read to succeed, got %v", err)
	}
	if erased.GetStatus() != "erased" || erased.GetEmail() != "" || erased.Phone != nil || erased.Address != nil {
		t.Fatalf("expected redacted empty contacts on erased patron, got %+v", erased)
	}
}

func TestLoans_DoubleCheckoutRejectedAtomically(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	now := time.Now().UTC()
	p1, c1 := setupPatronAndCopy(t, e, "dc1-"+uuid.NewString()+"@example.com")
	p2, _ := setupPatronAndCopy(t, e, "dc2-"+uuid.NewString()+"@example.com")

	if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
		LoanId: uuid.NewString(), PatronId: p1, CopyId: c1, CheckedOutAt: timestamppb.New(now),
	}); err != nil {
		t.Fatal(err)
	}
	// Do NOT drain yet — loans.copy_availability is still "available", so DB partial unique index must catch it!
	err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
		LoanId: uuid.NewString(), PatronId: p2, CopyId: c1, CheckedOutAt: timestamppb.New(now),
	})
	if !command.IsRejected(err) {
		t.Fatalf("expected atomic rejection on concurrent double-checkout, got %v", err)
	}
	loansResp, err := query.Execute[*loansqryv1.ListPatronLoansResponse](ctx, e.loansQry, &loansqryv1.ListPatronLoans{PatronId: p1})
	if err != nil || len(loansResp.GetLoans()) != 1 {
		t.Fatalf("expected 1 active loan for p1, got %+v err=%v", loansResp, err)
	}
}

func TestPatrons_ListActiveAndErasedMixedPage(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	now := time.Now().UTC()

	aliceID := uuid.NewString()
	bobID := uuid.NewString()
	charlieID := uuid.NewString()
	aliceEmail := "list-alice-" + aliceID + "@example.com"
	bobEmail := "list-bob-" + bobID + "@example.com"
	charlieEmail := "list-charlie-" + charlieID + "@example.com"

	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: aliceID, FullName: "Alice Full", Email: aliceEmail,
		Phone: strPtr("555-1111"), Address: strPtr("1 Main St"), RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: bobID, FullName: "Bob Minimal", Email: bobEmail, RegisteredAt: timestamppb.New(now.Add(time.Second)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: charlieID, FullName: "Charlie Erased", Email: charlieEmail, RegisteredAt: timestamppb.New(now.Add(2 * time.Second)),
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.ErasePatronData{
		PatronId: charlieID, ErasedAt: timestamppb.New(now.Add(3 * time.Second)),
	}); err != nil {
		t.Fatal(err)
	}

	resp, err := query.Execute[*patronsqryv1.ListPatronsResponse](ctx, e.patronsQry, &patronsqryv1.ListPatrons{Limit: 100, Offset: 0})
	if err != nil {
		t.Fatalf("ListPatrons failed on mixed active+erased page: %v", err)
	}
	found := make(map[string]*patronsqryv1.PatronProfile, len(resp.GetPatrons()))
	for _, p := range resp.GetPatrons() {
		found[p.GetPatronId()] = p
	}
	if a := found[aliceID]; a == nil || a.GetEmail() != aliceEmail || a.GetPhone() != "555-1111" || a.GetAddress() != "1 Main St" {
		t.Fatalf("alice missing or improperly decrypted in list: %+v", a)
	}
	if b := found[bobID]; b == nil || b.GetEmail() != bobEmail || b.Phone != nil || b.Address != nil {
		t.Fatalf("bob missing or improperly decrypted in list: %+v", b)
	}
	if c := found[charlieID]; c == nil || c.GetStatus() != "erased" || c.GetEmail() != "" || c.Phone != nil || c.Address != nil {
		t.Fatalf("charlie missing or not redacted in list: %+v", c)
	}
}

func TestConflicts_DuplicateIDsAndSuspendedUpdate(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	now := time.Now().UTC()

	pid := uuid.NewString()
	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: pid, FullName: "Dup ID Patron", Email: "dupid-" + pid + "@example.com", RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatal(err)
	}
	dupPatronErr := e.patronsCmd.Dispatch(ctx, &patronscmdv1.RegisterPatron{
		PatronId: pid, FullName: "Dup ID Patron", Email: "dupid2-" + pid + "@example.com", RegisteredAt: timestamppb.New(now),
	})
	if !command.IsRejected(dupPatronErr) || !strings.Contains(dupPatronErr.Error(), patronspub.ErrConflict.Error()) {
		t.Fatalf("expected conflict on duplicate patron_id, got %v", dupPatronErr)
	}

	if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.SuspendPatron{
		PatronId: pid, Reason: "hold", SuspendedAt: timestamppb.New(now.Add(time.Minute)),
	}); err != nil {
		t.Fatal(err)
	}
	suspErr := e.patronsCmd.Dispatch(ctx, &patronscmdv1.UpdatePatronContact{
		PatronId: pid, FullName: "Changed", Email: "changed-" + pid + "@example.com", UpdatedAt: timestamppb.New(now.Add(2 * time.Minute)),
	})
	if !command.IsRejected(suspErr) || !strings.Contains(suspErr.Error(), patronspub.ErrConflict.Error()) {
		t.Fatalf("expected conflict updating suspended patron, got %v", suspErr)
	}

	cid := uuid.NewString()
	if err := e.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
		CopyId: cid, Isbn: "978-9999", Title: "Dup Copy", Author: "Auth", Branch: "main", RegisteredAt: timestamppb.New(now),
	}); err != nil {
		t.Fatal(err)
	}
	dupCopyErr := e.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
		CopyId: cid, Isbn: "978-9999", Title: "Dup Copy", Author: "Auth", Branch: "main", RegisteredAt: timestamppb.New(now),
	})
	if !command.IsRejected(dupCopyErr) || !strings.Contains(dupCopyErr.Error(), catalogpub.ErrConflict.Error()) {
		t.Fatalf("expected conflict on duplicate copy_id, got %v", dupCopyErr)
	}
}

func TestFinesAndAudit_OnConflictDoNothingIdempotent(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	now := time.Now().UTC()
	loanID := uuid.NewString()
	patronID := uuid.NewString()
	copyID := uuid.NewString()

	// Two DIFFERENT fine_ids for the SAME loan_id must succeed idempotently without aborting tx (25P02).
	if err := e.finesCmd.Dispatch(ctx, finesdomain.AssessLateFee{
		FineID: uuid.NewString(), LoanID: loanID, PatronID: patronID, CopyID: copyID,
		OverdueDays: 2, AmountCents: 200, Currency: "USD", AssessedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.finesCmd.Dispatch(ctx, finesdomain.AssessLateFee{
		FineID: uuid.NewString(), LoanID: loanID, PatronID: patronID, CopyID: copyID,
		OverdueDays: 2, AmountCents: 200, Currency: "USD", AssessedAt: now,
	}); err != nil {
		t.Fatalf("expected idempotent ON CONFLICT DO NOTHING for duplicate loan_id fine, got %v", err)
	}
	finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](ctx, e.finesQry, &finesqryv1.ListPatronFines{PatronId: patronID})
	if err != nil || len(finesResp.GetFines()) != 1 {
		t.Fatalf("expected exactly 1 fine for loan_id, got %+v err=%v", finesResp, err)
	}

	// Two DIFFERENT record_ids for the SAME (action, loan_id) must succeed idempotently without aborting tx.
	if err := e.auditCmd.Dispatch(ctx, auditdomain.RecordAuditEntry{
		RecordID: uuid.NewString(), Action: auditdomain.ActionCopyReturned,
		LoanID: loanID, PatronID: patronID, CopyID: copyID, Damaged: false, OverdueDays: 2, OccurredAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.auditCmd.Dispatch(ctx, auditdomain.RecordAuditEntry{
		RecordID: uuid.NewString(), Action: auditdomain.ActionCopyReturned,
		LoanID: loanID, PatronID: patronID, CopyID: copyID, Damaged: false, OverdueDays: 2, OccurredAt: now,
	}); err != nil {
		t.Fatalf("expected idempotent ON CONFLICT DO NOTHING for duplicate (action, loan_id) audit, got %v", err)
	}
	audResp, err := query.Execute[*auditqryv1.ListAuditRecordsResponse](ctx, e.auditQry, &auditqryv1.ListAuditRecords{LoanId: &loanID, Action: strPtr(auditdomain.ActionCopyReturned)})
	if err != nil || len(audResp.GetRecords()) != 1 {
		t.Fatalf("expected exactly 1 audit record, got %+v err=%v", audResp, err)
	}
}

func TestRelease2_CumulativeBalancesIdempotencyAndOverride(t *testing.T) {
	e := newTestEnv(t, nil)
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	readBalance := func(patronID string) int64 {
		t.Helper()
		var bal int64
		if err := sharedAdminPool.QueryRow(ctx, `SELECT total_unpaid_cents FROM fines.patron_fine_balances WHERE patron_id = $1`, patronID).Scan(&bal); err != nil {
			t.Fatalf("read balance for %s: %v", patronID, err)
		}
		return bal
	}

	// Case A: $6.00 assessed (active), pay $6.00 (balance=0), assess $5.00 (balance=500, still active).
	t.Run("paid balance resets before next fine", func(t *testing.T) {
		pid, c1 := setupPatronAndCopy(t, e, "bal-reset-"+uuid.NewString()+"@example.com", base)
		c2 := uuid.NewString()
		if err := e.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
			CopyId: c2, Isbn: "978-0010", Title: "Book B", Author: "Auth", Branch: "main", RegisteredAt: timestamppb.New(base),
		}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)

		l1 := uuid.NewString()
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{LoanId: l1, PatronId: pid, CopyId: c1, CheckedOutAt: timestamppb.New(base)}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		// 20 days after checkout = 6 days overdue ($6.00)
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{LoanId: l1, Damaged: false, ReturnedAt: timestamppb.New(base.Add(20 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		if got := readBalance(pid); got != 600 {
			t.Fatalf("expected balance 600, got %d", got)
		}
		prof, err := query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "active" {
			t.Fatalf("expected active after $6.00 fine, got %+v err=%v", prof, err)
		}
		finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](ctx, e.finesQry, &finesqryv1.ListPatronFines{PatronId: pid})
		if err != nil || len(finesResp.GetFines()) != 1 {
			t.Fatalf("expected 1 fine, got %+v err=%v", finesResp, err)
		}
		if err := e.finesCmd.Dispatch(ctx, &finescmdv1.PayFine{FineId: finesResp.GetFines()[0].GetFineId(), PaidAt: timestamppb.New(base.Add(21 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		if got := readBalance(pid); got != 0 {
			t.Fatalf("expected balance 0 after paying $6.00, got %d", got)
		}

		// Second loan returned 5 days overdue ($5.00) -> cumulative open balance is 500 (<1000), MUST stay active!
		l2 := uuid.NewString()
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{LoanId: l2, PatronId: pid, CopyId: c2, CheckedOutAt: timestamppb.New(base.Add(22 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{LoanId: l2, Damaged: false, ReturnedAt: timestamppb.New(base.Add(41 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		if got := readBalance(pid); got != 500 {
			t.Fatalf("expected balance 500, got %d", got)
		}
		prof, err = query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "active" {
			t.Fatalf("expected active with 500 open cents after prior payment, got %+v err=%v", prof, err)
		}

		// Waive decrements balance to 0.
		finesResp, err = query.Execute[*finesqryv1.ListPatronFinesResponse](ctx, e.finesQry, &finesqryv1.ListPatronFines{PatronId: pid, Status: strPtr("open")})
		if err != nil || len(finesResp.GetFines()) != 1 {
			t.Fatalf("expected 1 open fine, got %+v err=%v", finesResp, err)
		}
		if err := e.finesCmd.Dispatch(ctx, &finescmdv1.WaiveFine{FineId: finesResp.GetFines()[0].GetFineId(), Reason: "goodwill", WaivedAt: timestamppb.New(base.Add(42 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		if got := readBalance(pid); got != 0 {
			t.Fatalf("expected balance 0 after waiving $5.00, got %d", got)
		}
	})

	// Case B: $6.00 + $4.00 = $10.00 -> auto-suspended, checkout blocked, paying does NOT lift, duplicate redelivery is no-op, manager override unlocks checkout.
	t.Run("cumulative threshold auto-suspends, stays suspended after pay, idempotent redelivery, manager override restores", func(t *testing.T) {
		pid, c1 := setupPatronAndCopy(t, e, "bal-thresh-"+uuid.NewString()+"@example.com", base)
		c2, c3 := uuid.NewString(), uuid.NewString()
		for _, cid := range []string{c2, c3} {
			if err := e.catalogCmd.Dispatch(ctx, &catalogcmdv1.RegisterCopy{
				CopyId: cid, Isbn: "978-0020", Title: "Book C", Author: "Auth", Branch: "main", RegisteredAt: timestamppb.New(base),
			}); err != nil {
				t.Fatal(err)
			}
		}
		e.drain(t)

		l1, l2 := uuid.NewString(), uuid.NewString()
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{LoanId: l1, PatronId: pid, CopyId: c1, CheckedOutAt: timestamppb.New(base)}); err != nil {
			t.Fatal(err)
		}
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{LoanId: l2, PatronId: pid, CopyId: c2, CheckedOutAt: timestamppb.New(base)}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)

		// Return l1 6 days overdue ($6.00) -> still active
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{LoanId: l1, Damaged: false, ReturnedAt: timestamppb.New(base.Add(20 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		if got := readBalance(pid); got != 600 {
			t.Fatalf("expected balance 600, got %d", got)
		}
		prof, err := query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "active" {
			t.Fatalf("expected active at 600 cents, got %+v err=%v", prof, err)
		}

		// Return l2 4 days overdue ($4.00) -> balance=1000 -> auto-suspended!
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.ReturnCopy{LoanId: l2, Damaged: false, ReturnedAt: timestamppb.New(base.Add(18 * 24 * time.Hour))}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		if got := readBalance(pid); got != 1000 {
			t.Fatalf("expected balance 1000, got %d", got)
		}
		prof, err = query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "suspended" {
			t.Fatalf("expected auto-suspended at 1000 cents, got %+v err=%v", prof, err)
		}
		verBeforeRedelivery := prof.GetVersion()

		// Duplicate fine_assessed.v1 redelivery MUST be an idempotent no-op (no version bump, no duplicate outbox).
		dupPayload, err := proto.Marshal(&finespubv1.FineAssessed{
			FineId: uuid.NewString(), LoanId: l2, PatronId: pid,
			AmountCents: 400, TotalUnpaidCents: 1000, Currency: "USD",
			AssessedAt: timestamppb.New(base.Add(18 * 24 * time.Hour)),
		})
		if err != nil {
			t.Fatal(err)
		}
		dupMsg, err := outbox.BuildMessage(uuid.NewString(), messaging.Envelope{
			Kind: messaging.KindEvent, Scope: messaging.ScopeContract,
			Type: finespub.TopicFineAssessed, BC: "fines",
			ContentType: messaging.ContentTypeProtobuf, EventID: uuid.NewString(),
			Encryption: messaging.EncryptionNone,
		}, dupPayload)
		if err != nil {
			t.Fatal(err)
		}
		dupMsg.SetContext(ctx)
		if err := e.subs[finespub.TopicFineAssessed][0].handler(dupMsg); err != nil {
			t.Fatalf("expected idempotent redelivery success, got %v", err)
		}
		e.drain(t)
		profAfterDup, err := query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || profAfterDup.GetVersion() != verBeforeRedelivery {
			t.Fatalf("expected version unchanged (%d) after duplicate fine_assessed redelivery, got %+v err=%v", verBeforeRedelivery, profAfterDup, err)
		}

		// Checkout MUST be blocked while suspended.
		blockedErr := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: pid, CopyId: c3, CheckedOutAt: timestamppb.New(base.Add(19 * 24 * time.Hour)),
		})
		if !command.IsRejected(blockedErr) {
			t.Fatalf("expected checkout blocked while auto-suspended, got %v", blockedErr)
		}

		// Paying all $10.00 MUST NOT auto-lift suspension.
		finesResp, err := query.Execute[*finesqryv1.ListPatronFinesResponse](ctx, e.finesQry, &finesqryv1.ListPatronFines{PatronId: pid, Status: strPtr("open")})
		if err != nil || len(finesResp.GetFines()) != 2 {
			t.Fatalf("expected 2 open fines, got %+v err=%v", finesResp, err)
		}
		for _, f := range finesResp.GetFines() {
			if err := e.finesCmd.Dispatch(ctx, &finescmdv1.PayFine{FineId: f.GetFineId(), PaidAt: timestamppb.New(base.Add(21 * 24 * time.Hour))}); err != nil {
				t.Fatal(err)
			}
		}
		e.drain(t)
		if got := readBalance(pid); got != 0 {
			t.Fatalf("expected balance 0 after paying both fines, got %d", got)
		}
		prof, err = query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "suspended" {
			t.Fatalf("expected patron to REMAIN suspended after paying fines, got %+v err=%v", prof, err)
		}

		// Duplicate AssessLateFee with different fine_id for l2 MUST NOT increment balance or publish outbox.
		var outboxBefore int
		if err := sharedAdminPool.QueryRow(ctx, `SELECT COUNT(*) FROM fines.outbox`).Scan(&outboxBefore); err != nil {
			t.Fatal(err)
		}
		if err := e.finesCmd.Dispatch(ctx, finesdomain.AssessLateFee{
			FineID: uuid.NewString(), LoanID: l2, PatronID: pid, CopyID: c2,
			OverdueDays: 4, AmountCents: 400, Currency: "USD", AssessedAt: base.Add(18 * 24 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		var outboxAfter int
		if err := sharedAdminPool.QueryRow(ctx, `SELECT COUNT(*) FROM fines.outbox`).Scan(&outboxAfter); err != nil {
			t.Fatal(err)
		}
		if outboxAfter != outboxBefore {
			t.Fatalf("expected duplicate AssessLateFee to emit zero outbox rows (before=%d after=%d)", outboxBefore, outboxAfter)
		}
		if got := readBalance(pid); got != 0 {
			t.Fatalf("expected duplicate AssessLateFee not to increment balance, got %d", got)
		}

		// Manager override lifts suspension, records audit fields, and unlocks checkout!
		if err := e.patronsCmd.Dispatch(ctx, &patronscmdv1.OverrideSuspension{
			PatronId: pid, Reason: "paid in full — manager override", OverriddenBy: "manager-e2e", OverriddenAt: timestamppb.New(base.Add(22 * 24 * time.Hour)),
		}); err != nil {
			t.Fatal(err)
		}
		e.drain(t)
		prof, err = query.Execute[*patronsqryv1.PatronProfile](ctx, e.patronsQry, &patronsqryv1.GetPatron{PatronId: pid})
		if err != nil || prof.GetStatus() != "active" || prof.GetLastOverriddenBy() != "manager-e2e" || prof.GetLastOverrideReason() != "paid in full — manager override" {
			t.Fatalf("unexpected patron profile after override: %+v err=%v", prof, err)
		}
		if err := e.loansCmd.Dispatch(ctx, &loanscmdv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: pid, CopyId: c3, CheckedOutAt: timestamppb.New(base.Add(23 * 24 * time.Hour)),
		}); err != nil {
			t.Fatalf("expected checkout unlocked after manager override, got %v", err)
		}
	})
}
