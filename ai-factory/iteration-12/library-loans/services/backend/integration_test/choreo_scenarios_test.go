//go:build integration

package integration_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	auditqueriesv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	catdomain "github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catalogcommandsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqueriesv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	finesdomain "github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finescommandsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	finesqueriesv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	lendingcommandsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	patdomain "github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patronscommandsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqueriesv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
)

func seedBookAndCopy(t *testing.T, ctx context.Context, bus *command.Bus, isbn, barcode string) (string, string) {
	t.Helper()
	bookID := uuid.NewString()
	copyID := uuid.NewString()
	if err := bus.Dispatch(ctx, &catalogcommandsv1.AddBook{
		BookId: bookID, Isbn: isbn, Title: "Go Systems", Author: "Kernighan",
	}); err != nil {
		t.Fatalf("seed book: %v", err)
	}
	if err := bus.Dispatch(ctx, &catalogcommandsv1.AddCopy{
		CopyId: copyID, BookId: bookID, Barcode: barcode,
	}); err != nil {
		t.Fatalf("seed copy: %v", err)
	}
	return bookID, copyID
}

func assertNoPlaintextCanary(t *testing.T, ctx context.Context, canaries ...string) {
	t.Helper()
	tables := []struct {
		query string
	}{
		{`SELECT COALESCE(email_ciphertext,'') || ' ' || COALESCE(phone_ciphertext,'') || ' ' || COALESCE(address_ciphertext,'') || ' ' || COALESCE(email_bidx,'') FROM patrons.patrons`},
		{`SELECT COALESCE(email_ciphertext,'') || ' ' || COALESCE(phone_ciphertext,'') || ' ' || COALESCE(address_ciphertext,'') || ' ' || COALESCE(email_bidx,'') FROM patrons.patron_directory`},
		{`SELECT COALESCE(encode(payload,'escape'),'') || ' ' || COALESCE(metadata::text,'') FROM infrastructure.outbox_messages`},
		{`SELECT COALESCE(encode(payload,'escape'),'') || ' ' || COALESCE(metadata::text,'') FROM infrastructure.poison_messages`},
	}
	for _, tbl := range tables {
		rows, err := sharedEnv.pool.Query(ctx, tbl.query)
		if err != nil {
			t.Fatalf("canary scan %s: %v", tbl.query, err)
		}
		for rows.Next() {
			var blob string
			if err := rows.Scan(&blob); err != nil {
				rows.Close()
				t.Fatalf("scan canary blob: %v", err)
			}
			for _, c := range canaries {
				if c != "" && strings.Contains(strings.ToLower(blob), strings.ToLower(c)) {
					rows.Close()
					t.Fatalf("PLAINTEXT CANARY LEAKED: %q found in query %s", c, tbl.query)
				}
			}
		}
		rows.Close()
	}
}

func TestPatronScenarios(t *testing.T) {
	t.Run("register-patron", func(t *testing.T) {
		sharedEnv.resetDB(t)
		ctx := choreo.WithFlowKey(context.Background(), "register-patron")
		id := uuid.NewString()
		email := "canary-ada@secret-example.test"
		phone := "555-CANARY-9012"
		addr := "42 Canary Boulevard"
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: id, FullName: "Ada Lovelace", Email: email, Phone: phone, Address: addr,
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		sharedEnv.drainEvents(t, ctx, false)

		assertNoPlaintextCanary(t, context.Background(), email, phone, addr)

		view, err := query.Execute[*patronsqueriesv1.PatronView](context.Background(), sharedEnv.app.QueryBus, &patronsqueriesv1.GetPatron{PatronId: id})
		if err != nil || view.GetEmail() != email || view.GetPhone() != phone || view.GetAddress() != addr {
			t.Fatalf("expected decrypted patron view, got %+v err=%v", view, err)
		}
	})

	t.Run("register-patron-duplicate-email-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &patronscommandsv1.RegisterPatron{
			PatronId: uuid.NewString(), FullName: "First", Email: "dup@example.com", Phone: "111", Address: "A St",
		}); err != nil {
			t.Fatalf("seed patron: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "register-patron-duplicate-email-rejected")
		err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: uuid.NewString(), FullName: "Second", Email: "DUP@example.com", Phone: "222", Address: "B St",
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected rejected duplicate email, got %v", err)
		}
	})

	t.Run("update-patron-contact", func(t *testing.T) {
		sharedEnv.resetDB(t)
		ctx := choreo.WithFlowKey(context.Background(), "update-patron-contact")
		id := uuid.NewString()
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: id, FullName: "Grace Hopper", Email: "grace@example.com", Phone: "555-1000", Address: "1 Navy St",
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		sharedEnv.drainOutboundOnly(t)
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.UpdatePatronContact{
			PatronId: id, Email: "grace.new@example.com", Phone: "555-2000", Address: "2 Compiler Rd",
		}); err != nil {
			t.Fatalf("UpdatePatronContact: %v", err)
		}
		assertNoPlaintextCanary(t, context.Background(), "grace.new@example.com", "555-2000", "2 Compiler Rd")
	})

	t.Run("erase-patron", func(t *testing.T) {
		sharedEnv.resetDB(t)
		ctx := choreo.WithFlowKey(context.Background(), "erase-patron")
		id := uuid.NewString()
		email := "erase-me@secret.test"
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: id, FullName: "Erase Me", Email: email, Phone: "555-9999", Address: "99 Gone St",
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.ErasePatron{PatronId: id}); err != nil {
			t.Fatalf("ErasePatron: %v", err)
		}
		sharedEnv.drainEvents(t, ctx, false)

		var emailCT, bidx *string
		if err := sharedEnv.pool.QueryRow(context.Background(), `SELECT email_ciphertext, email_bidx FROM patrons.patrons WHERE patron_id = $1`, id).Scan(&emailCT, &bidx); err != nil {
			t.Fatalf("query erased row: %v", err)
		}
		if emailCT != nil || bidx != nil {
			t.Fatalf("expected NULL ciphertext and email_bidx after erasure")
		}
		destroyed, err := sharedEnv.app.Crypto.KeyStore.IsDestroyed(context.Background(), sharedEnv.pool, "patron_contact", id)
		if err != nil || !destroyed {
			t.Fatalf("expected destroyed DEK tombstone, got destroyed=%v err=%v", destroyed, err)
		}
		// Post-erasure update rejected.
		err = sharedEnv.app.CommandBus.Dispatch(context.Background(), &patronscommandsv1.UpdatePatronContact{
			PatronId: id, Email: "new@example.com", Phone: "123", Address: "New",
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected post-erasure update rejected, got %v", err)
		}
	})

	t.Run("lift-patron-suspension-by-manager", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		ctx := choreo.WithFlowKey(bg, "lift-patron-suspension-by-manager")
		id := uuid.NewString()
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: id, FullName: "Manager Lift", Email: "lift-mgr@example.com", Phone: "555-3333", Address: "3 Lift Ln",
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		sharedEnv.drainOutboundOnly(t)
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, patdomain.SuspendPatron{
			PatronID: id, Reason: "unpaid fines >= $10.00", UnpaidCents: 1000,
		}); err != nil {
			t.Fatalf("seed suspend: %v", err)
		}
		if err := sharedEnv.app.CommandBus.Dispatch(withActor(ctx, "Manager"), &patronscommandsv1.LiftPatronSuspension{
			PatronId: id, LiftedBy: "manager", Reason: "waived by manager",
		}); err != nil {
			t.Fatalf("LiftPatronSuspension: %v", err)
		}
	})

	t.Run("lift-patron-suspension-not-suspended-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		ctx := choreo.WithFlowKey(context.Background(), "lift-patron-suspension-not-suspended-rejected")
		id := uuid.NewString()
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
			PatronId: id, FullName: "Active Patron", Email: "active-lift@example.com", Phone: "555-4444", Address: "4 Active Ln",
		}); err != nil {
			t.Fatalf("RegisterPatron: %v", err)
		}
		sharedEnv.drainOutboundOnly(t)
		err := sharedEnv.app.CommandBus.Dispatch(withActor(ctx, "Manager"), &patronscommandsv1.LiftPatronSuspension{
			PatronId: id, LiftedBy: "manager", Reason: "oops",
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected lift non-suspended rejected, got %v", err)
		}
	})
}

func TestCatalogScenarios(t *testing.T) {
	t.Run("add-book-and-copy", func(t *testing.T) {
		sharedEnv.resetDB(t)
		ctx := choreo.WithFlowKey(context.Background(), "add-book-and-copy")
		seedBookAndCopy(t, ctx, sharedEnv.app.CommandBus, "978-0134190440", "BC-100")
	})

	t.Run("add-book-duplicate-isbn-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-DUP", "BC-101")
		ctx := choreo.WithFlowKey(bg, "add-book-duplicate-isbn-rejected")
		err := sharedEnv.app.CommandBus.Dispatch(ctx, &catalogcommandsv1.AddBook{
			BookId: uuid.NewString(), Isbn: "978-DUP", Title: "Dup", Author: "Auth",
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected duplicate ISBN rejection, got %v", err)
		}
	})

	t.Run("release-quarantined-copy", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-QUAR", "BC-Q1")
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, catdomain.QuarantineCopy{CopyID: copyID, Reason: "returned damaged"}); err != nil {
			t.Fatalf("quarantine copy: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "release-quarantined-copy")
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &catalogcommandsv1.ReleaseCopyFromQuarantine{CopyId: copyID}); err != nil {
			t.Fatalf("release copy: %v", err)
		}
	})

	t.Run("retire-copy", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-RET", "BC-R1")
		ctx := choreo.WithFlowKey(bg, "retire-copy")
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &catalogcommandsv1.RetireCopy{CopyId: copyID}); err != nil {
			t.Fatalf("retire copy: %v", err)
		}
	})
}

func TestLendingAndFinesScenarios(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	t.Run("checkout-and-return-intact", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-L1", "BC-L1")
		ctx := choreo.WithFlowKey(bg, "checkout-and-return-intact")
		loanID := uuid.NewString()
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.CheckoutCopy{
			LoanId: loanID, PatronId: uuid.NewString(), CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(now.Add(14 * 24 * time.Hour)),
		}); err != nil {
			t.Fatalf("CheckoutCopy: %v", err)
		}
		sharedEnv.drainUnguardedOnly(t, ctx)
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.ReturnCopy{
			LoanId: loanID, ReturnedAt: timestamppb.New(now.Add(2 * 24 * time.Hour)), Damaged: false,
		}); err != nil {
			t.Fatalf("ReturnCopy: %v", err)
		}
		sharedEnv.drainUnguardedOnly(t, ctx)
	})

	t.Run("checkout-duplicate-copy-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-L2", "BC-L2")
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &lendingcommandsv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: uuid.NewString(), CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(now.Add(14 * 24 * time.Hour)),
		}); err != nil {
			t.Fatalf("seed checkout: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "checkout-duplicate-copy-rejected")
		err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.CheckoutCopy{
			LoanId: uuid.NewString(), PatronId: uuid.NewString(), CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(now.Add(14 * 24 * time.Hour)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected duplicate checkout rejected, got %v", err)
		}
	})

	t.Run("return-already-returned-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-L3", "BC-L3")
		loanID := uuid.NewString()
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &lendingcommandsv1.CheckoutCopy{
			LoanId: loanID, PatronId: uuid.NewString(), CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(now.Add(14 * 24 * time.Hour)),
		}); err != nil {
			t.Fatalf("seed checkout: %v", err)
		}
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &lendingcommandsv1.ReturnCopy{
			LoanId: loanID, ReturnedAt: timestamppb.New(now.Add(time.Hour)),
		}); err != nil {
			t.Fatalf("seed return: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "return-already-returned-rejected")
		err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.ReturnCopy{
			LoanId: loanID, ReturnedAt: timestamppb.New(now.Add(2 * time.Hour)),
		})
		if !command.IsRejected(err) {
			t.Fatalf("expected double return rejected, got %v", err)
		}
	})

	t.Run("pay-fine", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		fineID := uuid.NewString()
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, finesdomain.AssessLateFee{
			FineID: fineID, LoanID: uuid.NewString(), PatronID: uuid.NewString(), OverdueDays: 3, AssessedAt: now,
		}); err != nil {
			t.Fatalf("seed fine: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "pay-fine")
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &finescommandsv1.PayFine{FineId: fineID}); err != nil {
			t.Fatalf("PayFine: %v", err)
		}
	})

	t.Run("pay-fine-already-paid-rejected", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		fineID := uuid.NewString()
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, finesdomain.AssessLateFee{
			FineID: fineID, LoanID: uuid.NewString(), PatronID: uuid.NewString(), OverdueDays: 2, AssessedAt: now,
		}); err != nil {
			t.Fatalf("seed fine: %v", err)
		}
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &finescommandsv1.PayFine{FineId: fineID}); err != nil {
			t.Fatalf("seed pay: %v", err)
		}
		ctx := choreo.WithFlowKey(bg, "pay-fine-already-paid-rejected")
		err := sharedEnv.app.CommandBus.Dispatch(ctx, &finescommandsv1.PayFine{FineId: fineID})
		if !command.IsRejected(err) {
			t.Fatalf("expected double pay rejected, got %v", err)
		}
	})
}

func TestCopyReturnJourneys(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	cases := []struct {
		slug       string
		damaged    bool
		overdueHrs int
		wantStatus string
		wantFine   bool
		wantCents  int64
	}{
		{"journey-return-intact-on-time", false, -24, "available", false, 0},
		{"journey-return-damaged-on-time", true, -24, "quarantined", false, 0},
		{"journey-return-intact-overdue", false, 50, "available", true, 300},
		{"journey-return-damaged-and-overdue", true, 50, "quarantined", true, 300},
	}

	for _, tc := range cases {
		t.Run(tc.slug, func(t *testing.T) {
			sharedEnv.resetDB(t)
			bg := context.Background()
			_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-"+tc.slug, "BC-"+tc.slug)
			patronID := uuid.NewString()
			loanID := uuid.NewString()
			dueAt := now.Add(14 * 24 * time.Hour)
			returnedAt := dueAt.Add(time.Duration(tc.overdueHrs) * time.Hour)

			ctx := choreo.WithFlowKey(bg, tc.slug)
			if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.CheckoutCopy{
				LoanId: loanID, PatronId: patronID, CopyId: copyID,
				CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(dueAt),
			}); err != nil {
				t.Fatalf("CheckoutCopy: %v", err)
			}
			sharedEnv.drainEvents(t, ctx, false)

			if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.ReturnCopy{
				LoanId: loanID, ReturnedAt: timestamppb.New(returnedAt), Damaged: tc.damaged,
			}); err != nil {
				t.Fatalf("ReturnCopy: %v", err)
			}
			sharedEnv.drainEvents(t, ctx, false)

			cv, err := query.Execute[*catalogqueriesv1.CopyView](bg, sharedEnv.app.QueryBus, &catalogqueriesv1.GetCopy{CopyId: copyID})
			if err != nil || cv.GetStatus() != tc.wantStatus {
				t.Fatalf("want copy status %s, got %s err=%v", tc.wantStatus, cv.GetStatus(), err)
			}
			audits, err := query.Execute[*auditqueriesv1.AuditRecordList](bg, sharedEnv.app.QueryBus, &auditqueriesv1.ListAuditRecords{LoanId: loanID})
			if err != nil || len(audits.GetRecords()) != 1 {
				t.Fatalf("want 1 audit record, got %d err=%v", len(audits.GetRecords()), err)
			}
			fines, err := query.Execute[*finesqueriesv1.FineList](bg, sharedEnv.app.QueryBus, &finesqueriesv1.ListPatronFines{PatronId: patronID})
			if err != nil {
				t.Fatalf("list fines: %v", err)
			}
			if tc.wantFine {
				if len(fines.GetFines()) != 1 || fines.GetFines()[0].GetAmountCents() != tc.wantCents {
					t.Fatalf("want 1 fine (%d cents), got %+v", tc.wantCents, fines.GetFines())
				}
			} else if len(fines.GetFines()) != 0 {
				t.Fatalf("want 0 fines, got %+v", fines.GetFines())
			}
		})
	}

	t.Run("journey-overdue-triggers-patron-suspension", func(t *testing.T) {
		sharedEnv.resetDB(t)
		bg := context.Background()
		patronID := uuid.NewString()
		if err := sharedEnv.seedApp.CommandBus.Dispatch(bg, &patronscommandsv1.RegisterPatron{
			PatronId: patronID, FullName: "Overdue Patron", Email: "overdue-susp@example.com", Phone: "555-5555", Address: "5 Overdue Ave",
		}); err != nil {
			t.Fatalf("seed patron: %v", err)
		}
		_, copyID := seedBookAndCopy(t, bg, sharedEnv.seedApp.CommandBus, "978-SUSP-J", "BC-SUSP-J")
		loanID := uuid.NewString()
		dueAt := now.Add(14 * 24 * time.Hour)
		returnedAt := dueAt.Add(10 * 24 * time.Hour)

		ctx := choreo.WithFlowKey(bg, "journey-overdue-triggers-patron-suspension")
		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.CheckoutCopy{
			LoanId: loanID, PatronId: patronID, CopyId: copyID,
			CheckedOutAt: timestamppb.New(now), DueAt: timestamppb.New(dueAt),
		}); err != nil {
			t.Fatalf("CheckoutCopy: %v", err)
		}
		sharedEnv.drainEvents(t, ctx, false)

		if err := sharedEnv.app.CommandBus.Dispatch(ctx, &lendingcommandsv1.ReturnCopy{
			LoanId: loanID, ReturnedAt: timestamppb.New(returnedAt), Damaged: false,
		}); err != nil {
			t.Fatalf("ReturnCopy: %v", err)
		}
		sharedEnv.drainEvents(t, ctx, true)

		pv, err := query.Execute[*patronsqueriesv1.PatronView](bg, sharedEnv.app.QueryBus, &patronsqueriesv1.GetPatron{PatronId: patronID})
		if err != nil || !pv.GetSuspended() || pv.GetUnpaidCents() != 1000 {
			t.Fatalf("expected suspended patron with 1000 unpaid_cents, got %+v err=%v", pv, err)
		}

		if err := sharedEnv.app.CommandBus.Dispatch(withActor(ctx, "Manager"), &patronscommandsv1.LiftPatronSuspension{
			PatronId: patronID, LiftedBy: "manager", Reason: "payment plan approved",
		}); err != nil {
			t.Fatalf("LiftPatronSuspension: %v", err)
		}
		pv, err = query.Execute[*patronsqueriesv1.PatronView](bg, sharedEnv.app.QueryBus, &patronsqueriesv1.GetPatron{PatronId: patronID})
		if err != nil || pv.GetSuspended() {
			t.Fatalf("expected unsuspended patron after lift, got %+v err=%v", pv, err)
		}
	})
}
