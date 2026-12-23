//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	contractsv1 "example.com/library-lending/backend/internal/component/lending/public/events/v1"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
)

type returnScenarioOptions struct {
	slug         string
	condition    string
	overdueBy    time.Duration
	wantCopy     string
	wantOverdue  int64
	wantFeeCents int64
	wantFee      bool
	seedPriorFee bool
}

func runReturnScenario(t *testing.T, opts returnScenarioOptions) {
	t.Helper()
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	patronEmail := "patron-" + patronID + "@example.com"
	checkedOutAt := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)

	setupPatron(t, app, patronID, "Return Patron", patronEmail, "+1 555 010 6000", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Return Test Copy", nil, checkedOutAt.Add(-24*time.Hour))
	if opts.seedPriorFee {
		seedPriorPersistedLateFee(t, app, patronID, checkedOutAt)
	}
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	returnedAt := dueAt.Add(opts.overdueBy)
	ctx := flowContext(opts.slug)
	status, body := app.requestJSON(ctx, "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   opts.condition,
		"returned_at": returnedAt.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("return loan status=%d body=%v", status, body)
	}
	if body["status"] != "returned" || body["condition"] != opts.condition {
		t.Fatalf("unexpected returned loan: %v", body)
	}
	if mustInt(t, body["overdue_days"]) != opts.wantOverdue || mustInt(t, body["late_fee_cents"]) != opts.wantFeeCents {
		t.Fatalf("unexpected overdue/fee in loan response: %v", body)
	}

	waitCopyStatus(t, app, copyID, opts.wantCopy)
	audits := waitAuditCount(t, app, loanID, 1)
	audit := audits[0].(map[string]any)
	if audit["condition"] != opts.condition || mustInt(t, audit["overdue_days"]) != opts.wantOverdue || mustInt(t, audit["late_fee_cents"]) != opts.wantFeeCents {
		t.Fatalf("unexpected return audit entry: %v", audit)
	}
	if opts.wantFee {
		fee := waitLateFee(t, app, loanID, true)
		if mustInt(t, fee["amount_cents"]) != opts.wantFeeCents || mustInt(t, fee["overdue_days"]) != opts.wantOverdue {
			t.Fatalf("unexpected late fee: %v", fee)
		}
		if opts.seedPriorFee {
			patron := waitPatronSuspension(t, app, patronID, true)
			if patron["suspended"] != true {
				t.Fatalf("second assessed late fee must suspend patron: %v", patron)
			}
			if suspendedAt := parseResponseTime(t, patron["suspended_at"], "suspended_at"); !suspendedAt.Equal(returnedAt) {
				t.Fatalf("suspended_at=%s, want triggering assessed_at=%s", suspendedAt, returnedAt)
			}
		}
	} else {
		waitLateFee(t, app, loanID, false)
	}

	contracts := app.awaitContract(t, loanReturnedContract, 1)
	if len(contracts) < 1 {
		t.Fatal("expected LoanReturned contract")
	}
	assertContractMetadata(t, contracts[0], loanReturnedContract, messaging.ContentTypeProtobuf)
	var returned contractsv1.LoanReturned
	if err := proto.Unmarshal(contracts[0].Payload, &returned); err != nil {
		t.Fatalf("decode LoanReturned contract: %v", err)
	}
	if returned.GetLoanId() != loanID || returned.GetCopyId() != copyID || returned.GetPatronId() != patronID ||
		returned.GetCondition() != opts.condition || returned.GetOverdueDays() != opts.wantOverdue ||
		returned.GetLateFeeCents() != opts.wantFeeCents || returned.GetDueAt() == nil || returned.GetReturnedAt() == nil {
		t.Fatalf("unexpected LoanReturned contract: %v", &returned)
	}
	assertNoContactPII(t, contracts[0], "Return Patron", patronEmail, "+1 555 010 6000")

	if opts.wantFee {
		feeContracts := app.awaitContract(t, lateFeeContract, 1)
		assertContractMetadata(t, feeContracts[0], lateFeeContract, messaging.ContentTypeProtobuf)
		var assessed contractsv1.LateFeeAssessed
		if err := proto.Unmarshal(feeContracts[0].Payload, &assessed); err != nil {
			t.Fatalf("decode LateFeeAssessed contract: %v", err)
		}
		if assessed.GetLoanId() != loanID || assessed.GetPatronId() != patronID ||
			assessed.GetAmountCents() != opts.wantFeeCents || assessed.GetOverdueDays() != opts.wantOverdue ||
			assessed.GetAssessedAt() == nil {
			t.Fatalf("unexpected LateFeeAssessed contract: %v", &assessed)
		}
		assertNoContactPII(t, feeContracts[0], "Return Patron", patronEmail, "+1 555 010 6000")
	}
}

func seedPriorPersistedLateFee(t *testing.T, app *testApp, patronID string, before time.Time) {
	t.Helper()
	priorCopyID := uuid.NewString()
	priorLoanID := uuid.NewString()
	checkedOutAt := before.Add(-16 * 24 * time.Hour)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	assessedAt := dueAt.Add(25 * time.Hour)
	setupCopy(t, app, priorCopyID, "Prior Late Fee Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, priorLoanID, priorCopyID, patronID, checkedOutAt, dueAt)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatalf("connect DB: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `
		INSERT INTO late_fees (loan_id, patron_id, amount_cents, overdue_days, assessed_at, version)
		VALUES ($1::uuid, $2::uuid, 100, 2, $3, 1)`,
		priorLoanID, patronID, assessedAt,
	); err != nil {
		t.Fatalf("seed prior persisted late fee: %v", err)
	}
}

func assertContractMetadata(t *testing.T, contract publishedContract, contractID string, contentType messaging.ContentType) {
	t.Helper()
	if contract.Metadata[messaging.MetaScope] != string(messaging.ScopeContract) ||
		contract.Metadata[messaging.MetaKind] != string(messaging.KindEvent) ||
		contract.Metadata[messaging.MetaBC] != reactors.BC ||
		contract.Metadata[messaging.MetaType] != contractID ||
		contract.Metadata[messaging.MetaContentType] != string(contentType) ||
		contract.Metadata[messaging.MetaEncryption] != string(messaging.EncryptionNone) {
		t.Fatalf("unexpected contract metadata: %v", contract.Metadata)
	}
}

func assertNoContactPII(t *testing.T, contract publishedContract, fullName, email, phone string) {
	t.Helper()
	haystack := append([]byte(nil), contract.Payload...)
	for key, value := range contract.Metadata {
		haystack = append(haystack, []byte(key)...)
		haystack = append(haystack, []byte(value)...)
	}
	for _, forbidden := range []string{fullName, email, phone} {
		if containsBytes(haystack, []byte(forbidden)) {
			t.Fatalf("contract contains forbidden patron contact data %q", forbidden)
		}
	}
}

func containsBytes(haystack, needle []byte) bool {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		match := true
		for j := range needle {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func TestLoanReturnIntactOnTimeFlow(t *testing.T) {
	runReturnScenario(t, returnScenarioOptions{
		slug:         "loan-return-intact-on-time",
		condition:    "intact",
		overdueBy:    0,
		wantCopy:     "available",
		wantOverdue:  0,
		wantFeeCents: 0,
		wantFee:      false,
	})
}

func TestLoanReturnDamagedOnTimeFlow(t *testing.T) {
	runReturnScenario(t, returnScenarioOptions{
		slug:         "loan-return-damaged-on-time",
		condition:    "damaged",
		overdueBy:    0,
		wantCopy:     "quarantined",
		wantOverdue:  0,
		wantFeeCents: 0,
		wantFee:      false,
	})
}

func TestLoanReturnIntactOverdueFlow(t *testing.T) {
	runReturnScenario(t, returnScenarioOptions{
		slug:         "loan-return-intact-overdue",
		condition:    "intact",
		overdueBy:    25 * time.Hour,
		wantCopy:     "available",
		wantOverdue:  2,
		wantFeeCents: 100,
		wantFee:      true,
		seedPriorFee: true,
	})
}

func TestLoanReturnDamagedOverdueFlow(t *testing.T) {
	runReturnScenario(t, returnScenarioOptions{
		slug:         "loan-return-damaged-overdue",
		condition:    "damaged",
		overdueBy:    25 * time.Hour,
		wantCopy:     "quarantined",
		wantOverdue:  2,
		wantFeeCents: 100,
		wantFee:      true,
		seedPriorFee: true,
	})
}

func TestLoanReturnRejectedWhenAlreadyReturnedFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Already Returned", "already@example.com", "+1 555 010 7000", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Already Returned Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	setupStatus, setupBody := app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": dueAt.Format(time.RFC3339Nano),
	})
	if setupStatus != 200 {
		t.Fatalf("setup return status=%d body=%v", setupStatus, setupBody)
	}
	waitCopyStatus(t, app, copyID, "available")

	ctx := flowContext("loan-return-rejected-when-already-returned")
	status, body := app.requestJSON(ctx, "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": dueAt.Add(time.Hour).Format(time.RFC3339Nano),
	})
	if status != 409 {
		t.Fatalf("expected 409 for already returned loan, got %d body=%v", status, body)
	}
	time.Sleep(300 * time.Millisecond)
	audits := waitAuditCount(t, app, loanID, 1)
	if len(audits) != 1 {
		t.Fatalf("rejected repeated return must not add audit entries, got %d", len(audits))
	}
	waitCopyStatus(t, app, copyID, "available")
	if got := countContracts(app.publishedSnapshot(), loanReturnedContract); got != 1 {
		t.Fatalf("rejected return must not publish another contract, got %d", got)
	}
}

func TestLoanReturnRejectedForInvalidConditionFlow(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 4, 1, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Invalid Condition", "invalid.condition@example.com", "+1 555 010 8000", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Invalid Condition Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)

	ctx := flowContext("loan-return-rejected-for-invalid-condition")
	status, body := app.requestJSON(ctx, "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "lost",
		"returned_at": dueAt.Format(time.RFC3339Nano),
	})
	if status != 400 {
		t.Fatalf("expected 400 for invalid return condition, got %d body=%v", status, body)
	}
	time.Sleep(300 * time.Millisecond)
	auditStatus, auditBody := app.requestJSON(context.Background(), "GET", "/v1/audit/returns?loan_id="+loanID, tokenLibrarian, nil)
	if auditStatus != 200 {
		t.Fatalf("audit list status=%d body=%v", auditStatus, auditBody)
	}
	if items, _ := auditBody["items"].([]any); len(items) != 0 {
		t.Fatalf("rejected return must not create audit entries, got %v", auditBody)
	}
	feeStatus, feeBody := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID+"/late-fee", tokenLibrarian, nil)
	if feeStatus != 404 {
		t.Fatalf("rejected return must not assess a late fee: status=%d body=%v", feeStatus, feeBody)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
	loanStatus, loanBody := app.requestJSON(context.Background(), "GET", "/v1/loans/"+loanID, tokenLibrarian, nil)
	if loanStatus != 200 || loanBody["status"] != "active" || loanBody["returned_at"] != nil {
		t.Fatalf("rejected return changed loan state: status=%d body=%v", loanStatus, loanBody)
	}
	if got := countContracts(app.publishedSnapshot(), loanReturnedContract); got != 0 {
		t.Fatalf("rejected return must not publish contract, got %d", got)
	}
}

func TestLoanReturnReleasesActiveLoanReservation(t *testing.T) {
	app := newTestApp(t)
	patronID := uuid.NewString()
	copyID := uuid.NewString()
	loanID := uuid.NewString()
	nextLoanID := uuid.NewString()
	checkedOutAt := time.Date(2026, 4, 2, 9, 0, 0, 0, time.UTC)
	dueAt := checkedOutAt.Add(14 * 24 * time.Hour)
	setupPatron(t, app, patronID, "Reservation Release", "reservation.release@example.com", "+1 555 010 9000", checkedOutAt.Add(-48*time.Hour))
	setupCopy(t, app, copyID, "Reservation Release Copy", nil, checkedOutAt.Add(-24*time.Hour))
	setupActiveLoan(t, app, loanID, copyID, patronID, checkedOutAt, dueAt)
	if got := countActiveLoanReservations(t, loanID); got != 1 {
		t.Fatalf("expected one active reservation after checkout, got %d", got)
	}

	status, body := app.requestJSON(context.Background(), "POST", "/v1/loans/"+loanID+"/return", tokenLibrarian, map[string]any{
		"condition":   "intact",
		"returned_at": dueAt.Format(time.RFC3339Nano),
	})
	if status != 200 {
		t.Fatalf("return status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "available")
	if got := countActiveLoanReservations(t, loanID); got != 0 {
		t.Fatalf("return must release the active loan reservation, got %d rows", got)
	}

	status, body = app.requestJSON(context.Background(), "POST", "/v1/loans", tokenLibrarian, map[string]any{
		"loan_id":        nextLoanID,
		"copy_id":        copyID,
		"patron_id":      patronID,
		"checked_out_at": dueAt.Add(time.Hour).Format(time.RFC3339Nano),
		"due_at":         dueAt.Add(15 * 24 * time.Hour).Format(time.RFC3339Nano),
	})
	if status != 201 {
		t.Fatalf("re-checkout after return failed: status=%d body=%v", status, body)
	}
	waitCopyStatus(t, app, copyID, "on_loan")
}

func countContracts(contracts []publishedContract, topic string) int {
	count := 0
	for _, contract := range contracts {
		if contract.Topic == topic {
			count++
		}
	}
	return count
}
