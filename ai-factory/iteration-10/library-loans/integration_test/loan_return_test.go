//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	evmsg "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/query"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/commands"
	pubevents "library-loans/internal/lending/public/events"
	"library-loans/internal/lending/public/queries"
)

func TestLoanConcurrencyAndReturnOutbox(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	borrowedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	dueAt := borrowedAt.Add(14 * 24 * time.Hour)

	patronID := newTestID("patron")
	copyID := newTestID("copy")
	loanID := newTestID("loan")

	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     patronID,
		FullName:     "Grace Hopper",
		Email:        "grace@example.com",
		Phone:        "+1-555-0142",
		RegisteredAt: borrowedAt,
	}); err != nil {
		t.Fatalf("RegisterPatron: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterCopyV1{
		CopyID:       copyID,
		ISBN:         "978-0201633610",
		Title:        "Design Patterns",
		Author:       "GoF",
		RegisteredAt: borrowedAt,
	}); err != nil {
		t.Fatalf("RegisterCopy: %v", err)
	}

	// Open loan.
	if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID:     loanID,
		CopyID:     copyID,
		PatronID:   patronID,
		BorrowedAt: borrowedAt,
		DueAt:      &dueAt,
	}); err != nil {
		t.Fatalf("OpenLoan: %v", err)
	}

	// Second concurrent loan on same copy fails via partial unique index.
	err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID:     newTestID("loan"),
		CopyID:     copyID,
		PatronID:   patronID,
		BorrowedAt: borrowedAt,
		DueAt:      &dueAt,
	})
	if !command.IsRejected(err) || !errors.Is(err, public.ErrCopyNotAvailable) {
		t.Fatalf("expected ErrCopyNotAvailable, got %v", err)
	}

	// Mark copy borrowed (policy command).
	if err := testApp.CommandBus.Dispatch(ctx, domain.MarkCopyBorrowed{
		CopyID:     copyID,
		LoanID:     loanID,
		BorrowedAt: borrowedAt,
	}); err != nil {
		t.Fatalf("MarkCopyBorrowed: %v", err)
	}

	// Return copy BOTH damaged and 25 hours overdue (ceiling -> 2 days -> 100 cents).
	returnedAt := dueAt.Add(25 * time.Hour)
	if err := testApp.CommandBus.Dispatch(ctx, commands.ReturnLoanV1{
		LoanID:     loanID,
		Condition:  domain.ConditionDamaged,
		ReturnedAt: returnedAt,
	}); err != nil {
		t.Fatalf("ReturnLoan: %v", err)
	}

	// Verify outbox contains LoanOpened (1) + LoanReturned internal (1) + LoanReturned contract (1) = 3 rows.
	var outboxCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&outboxCount); err != nil {
		t.Fatalf("count outbox_messages: %v", err)
	}
	if outboxCount != 3 {
		t.Fatalf("expected 3 outbox rows, got %d", outboxCount)
	}

	// Verify published contract payload & canonical headers (no patron PII).
	rows, err := testPool.Query(ctx, `SELECT payload, metadata FROM outbox_messages ORDER BY "offset" ASC`)
	if err != nil {
		t.Fatalf("query outbox_messages: %v", err)
	}
	defer rows.Close()
	foundContract := false
	for rows.Next() {
		var rawPayload []byte
		var rawMeta []byte
		if err := rows.Scan(&rawPayload, &rawMeta); err != nil {
			t.Fatalf("scan outbox row: %v", err)
		}
		var outer struct {
			Topic    string            `json:"destination_topic"`
			Payload  []byte            `json:"payload"`
			Metadata map[string]string `json:"metadata"`
		}
		if err := json.Unmarshal(rawPayload, &outer); err != nil {
			t.Fatalf("decode forwarder envelope: %v", err)
		}
		if outer.Metadata[evmsg.MetaEncryption] != string(evmsg.EncryptionNone) {
			t.Fatalf("expected encryption=none, got %q", outer.Metadata[evmsg.MetaEncryption])
		}
		if outer.Metadata[evmsg.MetaBC] != pubevents.BoundedContext {
			t.Fatalf("expected bc=lending, got %q", outer.Metadata[evmsg.MetaBC])
		}
		if outer.Topic == pubevents.TopicContractLoanReturned {
			foundContract = true
			var c pubevents.LoanReturnedV1
			if err := json.Unmarshal(outer.Payload, &c); err != nil {
				t.Fatalf("decode LoanReturnedV1 contract: %v", err)
			}
			if c.LoanID != loanID || c.CopyID != copyID || c.PatronID != patronID || c.Condition != domain.ConditionDamaged || c.OverdueDays != 2 {
				t.Fatalf("unexpected contract payload: %+v", c)
			}
		}
	}
	if !foundContract {
		t.Fatalf("expected %s contract row in outbox_messages", pubevents.TopicContractLoanReturned)
	}

	// Dispatch LoanReturnPolicy commands and verify all 3 outcomes persist.
	ev := eventsv1.LoanReturned{
		LoanID:      loanID,
		CopyID:      copyID,
		PatronID:    patronID,
		DueAt:       dueAt,
		ReturnedAt:  returnedAt,
		Condition:   domain.ConditionDamaged,
		OverdueDays: 2,
	}
	for _, cmd := range domain.LoanReturnPolicy(ev) {
		if err := testApp.CommandBus.Dispatch(ctx, cmd); err != nil {
			t.Fatalf("dispatch policy cmd %T: %v", cmd, err)
		}
	}

	copyView, err := query.Execute[queries.CopyView](ctx, testApp.QueryBus, queries.GetCopyV1{CopyID: copyID})
	if err != nil {
		t.Fatalf("GetCopy: %v", err)
	}
	if copyView.Status != "quarantined" {
		t.Fatalf("expected copy quarantined, got %s", copyView.Status)
	}

	audits, err := query.Execute[[]queries.AuditEntryView](ctx, testApp.QueryBus, queries.ListAuditEntriesByLoanV1{LoanID: loanID})
	if err != nil {
		t.Fatalf("ListAuditEntriesByLoan: %v", err)
	}
	if len(audits) != 1 || audits[0].Condition != "damaged" || audits[0].OverdueDays != 2 {
		t.Fatalf("unexpected audit entries: %+v", audits)
	}

	fees, err := query.Execute[[]queries.LateFeeView](ctx, testApp.QueryBus, queries.ListLateFeesByLoanV1{LoanID: loanID})
	if err != nil {
		t.Fatalf("ListLateFeesByLoan: %v", err)
	}
	if len(fees) != 1 || fees[0].OverdueDays != 2 || fees[0].AmountCents != 100 || fees[0].Status != "unpaid" {
		t.Fatalf("unexpected late fees: %+v", fees)
	}

	// Pay late fee.
	if err := testApp.CommandBus.Dispatch(ctx, commands.PayLateFeeV1{
		LateFeeID: fees[0].LateFeeID,
		PaidAt:    returnedAt.Add(time.Hour),
	}); err != nil {
		t.Fatalf("PayLateFee: %v", err)
	}
	fees, err = query.Execute[[]queries.LateFeeView](ctx, testApp.QueryBus, queries.ListLateFeesByLoanV1{LoanID: loanID})
	if err != nil {
		t.Fatalf("ListLateFeesByLoan after pay: %v", err)
	}
	if fees[0].Status != "paid" {
		t.Fatalf("expected paid fee, got %s", fees[0].Status)
	}
}

func TestOpenLoanPrerequisitesAndConcurrency(t *testing.T) {
	resetDB(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Unknown patron & copy rejections.
	copyID := newTestID("copy")
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterCopyV1{
		CopyID: copyID, ISBN: "978-0", Title: "Book", Author: "Author", RegisteredAt: now,
	}); err != nil {
		t.Fatalf("RegisterCopy: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID: newTestID("loan"), CopyID: copyID, PatronID: "missing-patron", BorrowedAt: now,
	}); !command.IsRejected(err) || !errors.Is(err, public.ErrPatronNotFound) {
		t.Fatalf("expected ErrPatronNotFound, got %v", err)
	}

	patronID := newTestID("patron")
	if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID: patronID, FullName: "Ada", Email: "race@example.com", Phone: "555", RegisteredAt: now,
	}); err != nil {
		t.Fatalf("RegisterPatron: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID: newTestID("loan"), CopyID: "missing-copy", PatronID: patronID, BorrowedAt: now,
	}); !command.IsRejected(err) || !errors.Is(err, public.ErrCopyNotFound) {
		t.Fatalf("expected ErrCopyNotFound, got %v", err)
	}

	// Concurrent OpenLoan race on the same copy: exactly 1 succeeds, 9 conflict.
	var okCount, conflictCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
				LoanID: newTestID("loan"), CopyID: copyID, PatronID: patronID, BorrowedAt: now,
			})
			if err == nil {
				okCount.Add(1)
			} else if command.IsRejected(err) && errors.Is(err, public.ErrCopyNotAvailable) {
				conflictCount.Add(1)
			} else {
				t.Errorf("unexpected OpenLoan race error: %v", err)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 9 {
		t.Fatalf("expected 1 ok / 9 conflicts, got %d ok / %d conflicts", okCount.Load(), conflictCount.Load())
	}

	// Concurrent RegisterPatron with identical patron_id & attributes: all succeed (no 500s).
	samePID := newTestID("patron")
	var regOK atomic.Int32
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := testApp.CommandBus.Dispatch(ctx, commands.RegisterPatronV1{
				PatronID: samePID, FullName: "Race Idem", Email: "race.idem@example.com", Phone: "555", RegisteredAt: now,
			}); err != nil {
				t.Errorf("unexpected RegisterPatron concurrent idem error: %v", err)
			} else {
				regOK.Add(1)
			}
		}()
	}
	wg.Wait()
	if regOK.Load() != 10 {
		t.Fatalf("expected 10/10 idempotent RegisterPatron, got %d", regOK.Load())
	}

	// Erased patron cannot open loan.
	if err := testApp.CommandBus.Dispatch(ctx, commands.ErasePatronV1{PatronID: patronID, ErasedAt: now}); err != nil {
		t.Fatalf("ErasePatron: %v", err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID: newTestID("loan"), CopyID: copyID, PatronID: patronID, BorrowedAt: now,
	}); !command.IsRejected(err) || !errors.Is(err, public.ErrPatronErased) {
		t.Fatalf("expected ErrPatronErased, got %v", err)
	}
}
