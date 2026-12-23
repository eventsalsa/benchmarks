//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestDuplicateLoanCheckedOutDeliveryRemainsIdempotent(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 5, 4, 10, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Duplicate Checkout Patron", "duplicate.checkout@example.com", "+1 555 014 0100", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Duplicate Checkout Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)
	versionBefore := copyVersion(t, copyID)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)

	var totalBefore int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&totalBefore); err != nil {
		t.Fatalf("count outbox rows before duplicate: %v", err)
	}
	var originalUUID string
	if err := conn.QueryRow(ctx, `
		SELECT uuid FROM outbox_messages
		WHERE convert_from(payload, 'UTF8')::json->>'destination_topic' = $1`, reactors.InternalTopicLoanCheckedOut,
	).Scan(&originalUUID); err != nil {
		t.Fatalf("find LoanCheckedOut outbox row: %v", err)
	}
	duplicateUUID := uuid.NewString()
	var duplicateTx string
	if err := conn.QueryRow(ctx, `
		INSERT INTO outbox_messages (uuid, payload, metadata, transaction_id)
		SELECT $1, payload, metadata, pg_current_xact_id()
		FROM outbox_messages WHERE uuid = $2
		RETURNING transaction_id::text`, duplicateUUID, originalUUID,
	).Scan(&duplicateTx); err != nil {
		t.Fatalf("duplicate LoanCheckedOut outbox row: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		var consumed bool
		if err := conn.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM outbox_offsets
				WHERE consumer_group = 'lending.outbox_forwarder'
				  AND last_processed_transaction_id >= $1::xid8
			)`, duplicateTx,
		).Scan(&consumed); err != nil {
			t.Fatalf("check outbox offset: %v", err)
		}
		if consumed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("duplicate LoanCheckedOut outbox row was not forwarded")
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)

	waitCopyStatus(t, app, copyID, "on_loan")
	if got := copyVersion(t, copyID); got != versionBefore {
		t.Fatalf("duplicate MarkCopyOnLoan must not change copy state version: before=%d after=%d", versionBefore, got)
	}
	var totalAfter int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM outbox_messages`).Scan(&totalAfter); err != nil {
		t.Fatalf("count outbox rows after duplicate: %v", err)
	}
	if totalAfter != totalBefore+1 {
		t.Fatalf("duplicate delivery must not emit additional outbox rows: before=%d after=%d", totalBefore, totalAfter)
	}
}

func TestDuplicateOutboxDeliveryRemainsIdempotent(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 5, 4, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Idempotent Patron", "idempotent@example.com", "+1 555 014 0000", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Idempotent Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": dueAt.Add(25 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	waitAuditCount(t, app, loanID, 1)
	waitLateFee(t, app, loanID, true)
	app.awaitContract(t, loanReturnedContract, 1)
	app.awaitContract(t, lateFeeContract, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)

	var originalUUID string
	if err := conn.QueryRow(ctx, `
		SELECT uuid FROM outbox_messages
		WHERE convert_from(payload, 'UTF8')::json->>'destination_topic' = 'lending.internal.LoanReturned'`,
	).Scan(&originalUUID); err != nil {
		t.Fatalf("find LoanReturned outbox row: %v", err)
	}
	duplicateUUID := uuid.NewString()
	var duplicateTx string
	if err := conn.QueryRow(ctx, `
		INSERT INTO outbox_messages (uuid, payload, metadata, transaction_id)
		SELECT $1, payload, metadata, pg_current_xact_id()
		FROM outbox_messages WHERE uuid = $2
		RETURNING transaction_id::text`, duplicateUUID, originalUUID,
	).Scan(&duplicateTx); err != nil {
		t.Fatalf("duplicate outbox row: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		var consumed bool
		if err := conn.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM outbox_offsets
				WHERE consumer_group = 'lending.outbox_forwarder'
				  AND last_processed_transaction_id >= $1::xid8
			)`, duplicateTx,
		).Scan(&consumed); err != nil {
			t.Fatalf("check outbox offset: %v", err)
		}
		if consumed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("duplicate outbox row was not forwarded")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Allow router handlers to process the duplicate delivery.
	time.Sleep(400 * time.Millisecond)

	audits := waitAuditCount(t, app, loanID, 1)
	if len(audits) != 1 {
		t.Fatalf("duplicate delivery must not create another audit entry, got %d", len(audits))
	}
	fee := waitLateFee(t, app, loanID, true)
	if mustInt(t, fee["amount_cents"]) != 100 || mustInt(t, fee["overdue_days"]) != 2 {
		t.Fatalf("duplicate delivery changed late fee: %v", fee)
	}
	waitCopyStatus(t, app, copyID, "available")

	var contractRows int
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox_messages
		WHERE convert_from(payload, 'UTF8')::json->>'destination_topic' = $1`, loanReturnedContract,
	).Scan(&contractRows); err != nil {
		t.Fatalf("count contract rows: %v", err)
	}
	if contractRows != 1 {
		t.Fatalf("duplicate delivery must not emit another contract row, got %d", contractRows)
	}
	var feeContractRows int
	if err := conn.QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox_messages
		WHERE convert_from(payload, 'UTF8')::json->>'destination_topic' = $1`, lateFeeContract,
	).Scan(&feeContractRows); err != nil {
		t.Fatalf("count fee contract rows: %v", err)
	}
	if feeContractRows != 1 {
		t.Fatalf("duplicate delivery must not emit another late fee contract row, got %d", feeContractRows)
	}
	if len(app.awaitContract(t, loanReturnedContract, 1)) != 1 {
		t.Fatalf("expected exactly one LoanReturned contract")
	}
	if len(app.awaitContract(t, lateFeeContract, 1)) != 1 {
		t.Fatalf("expected exactly one LateFeeAssessed contract")
	}
}
