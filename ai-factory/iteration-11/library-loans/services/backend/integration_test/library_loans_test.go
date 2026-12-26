//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"log/slog"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	"github.com/example/library-loans/services/backend/internal/delivery/http/rest"
)

const testAPIToken = "integration-test-token"

var (
	testPool  *pgxpool.Pool
	testBuses *bootstrap.Buses
	testSrv   *httptest.Server
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgC, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("library_loans"),
		postgres.WithUsername("library"),
		postgres.WithPassword("library"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	dsn, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgC.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "postgres dsn: %v\n", err)
		os.Exit(1)
	}

	pool, err := bootstrap.OpenPool(ctx, dsn, 10)
	if err != nil {
		_ = pgC.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "open pool: %v\n", err)
		os.Exit(1)
	}
	if err := bootstrap.RunMigrations(ctx, pool); err != nil {
		pool.Close()
		_ = pgC.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "migrations: %v\n", err)
		os.Exit(1)
	}

	cfg := bootstrap.Config{
		DatabaseURL:           dsn,
		APIToken:              testAPIToken,
		PatronKEKID:           "test-v1",
		PatronKEK:             []byte("0123456789abcdef0123456789abcdef"),
		PatronEmailHMACSecret: []byte("fedcba9876543210fedcba9876543210"),
	}
	enc, err := bootstrap.NewEncryption(cfg)
	if err != nil {
		pool.Close()
		_ = pgC.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "encryption: %v\n", err)
		os.Exit(1)
	}
	wmLogger := watermill.NewSlogLogger(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	buses, err := bootstrap.NewBuses(pool, enc, wmLogger)
	if err != nil {
		pool.Close()
		_ = pgC.Terminate(ctx)
		fmt.Fprintf(os.Stderr, "buses: %v\n", err)
		os.Exit(1)
	}

	testPool = pool
	testBuses = buses
	testSrv = httptest.NewServer(rest.NewServer(buses.Command, buses.Query).Handler(testAPIToken))

	code := m.Run()
	testSrv.Close()
	pool.Close()
	_ = pgC.Terminate(ctx)
	os.Exit(code)
}

func doJSON(t *testing.T, method, path string, body any, auth bool) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, testSrv.URL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if auth {
		req.Header.Set("Authorization", "Bearer "+testAPIToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	return resp, out.Bytes()
}

func TestAuthAndHealth(t *testing.T) {
	resp, _ := doJSON(t, http.MethodGet, "/healthz", nil, false)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, http.MethodGet, "/api/v1/patrons", nil, false)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /api/v1/patrons, got %d", resp.StatusCode)
	}
}

func TestPatronEncryptionDuplicateAndErasure(t *testing.T) {
	ctx := context.Background()
	email := "secret-ada@example.org"
	phone := "555-987-6543"
	addr := "42 Hidden Street"

	resp, raw := doJSON(t, http.MethodPost, "/api/v1/patrons", map[string]string{
		"full_name": "Ada Secret",
		"email":     email,
		"phone":     phone,
		"address":   addr,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register patron: status=%d body=%s", resp.StatusCode, raw)
	}
	var created struct {
		PatronID string `json:"patron_id"`
	}
	_ = json.Unmarshal(raw, &created)

	// Duplicate email rejected cleanly (case/whitespace insensitive).
	resp, _ = doJSON(t, http.MethodPost, "/api/v1/patrons", map[string]string{
		"full_name": "Ada Dup",
		"email":     "  SECRET-ADA@EXAMPLE.ORG ",
	}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d", resp.StatusCode)
	}

	// Verify DB contains zero plaintext PII.
	var emailEnc, phoneEnc, addrEnc, emailBidx []byte
	err := testPool.QueryRow(ctx, `
		SELECT email_enc, phone_enc, address_enc, email_bidx
		FROM patrons.patrons WHERE patron_id = $1
	`, created.PatronID).Scan(&emailEnc, &phoneEnc, &addrEnc, &emailBidx)
	if err != nil {
		t.Fatalf("query patrons.patrons: %v", err)
	}
	for _, secret := range []string{email, phone, addr} {
		if strings.Contains(string(emailEnc), secret) || strings.Contains(string(phoneEnc), secret) || strings.Contains(string(addrEnc), secret) {
			t.Fatalf("plaintext secret %q leaked into database ciphertext column", secret)
		}
	}
	if len(emailBidx) == 0 {
		t.Fatalf("expected non-empty email_bidx")
	}

	// Erase patron -> scrubs ciphertext + bidx + creates tombstone + redacts read model.
	resp, raw = doJSON(t, http.MethodDelete, "/api/v1/patrons/"+created.PatronID, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("erase patron: status=%d body=%s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, "/api/v1/patrons/"+created.PatronID, nil, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get erased patron: status=%d body=%s", resp.StatusCode, raw)
	}
	var view patronspub.PatronView
	_ = json.Unmarshal(raw, &view)
	if view.Status != "erased" || view.Email != "" || view.Phone != "" || view.Address != "" {
		t.Fatalf("expected redacted erased patron, got %+v", view)
	}

	// Update contact after erasure rejected (410 Gone).
	resp, _ = doJSON(t, http.MethodPut, "/api/v1/patrons/"+created.PatronID+"/contact", map[string]string{
		"email": "after-erase@example.org",
	}, true)
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("expected 410 on update after erasure, got %d", resp.StatusCode)
	}
}

func TestLoanConstraintsAndDamagedOverdueOutbox(t *testing.T) {
	ctx := context.Background()

	// Create patron & book & copy
	resp, raw := doJSON(t, http.MethodPost, "/api/v1/patrons", map[string]string{
		"full_name": "Borrower One",
		"email":     "borrower-one@example.org",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register patron: %d %s", resp.StatusCode, raw)
	}
	var p struct {
		PatronID string `json:"patron_id"`
	}
	_ = json.Unmarshal(raw, &p)

	resp, raw = doJSON(t, http.MethodPost, "/api/v1/books", map[string]string{
		"isbn": "ISBN-INT-1", "title": "Clean Arch", "author": "Martin",
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register book: %d %s", resp.StatusCode, raw)
	}
	var b struct {
		BookID string `json:"book_id"`
	}
	_ = json.Unmarshal(raw, &b)

	// Sync patron active status into loans schema (simulating worker ACL delivery).
	if err := testBuses.Command.Dispatch(ctx, loanspub.SyncPatronStatus{
		PatronID: p.PatronID, Status: "active", SyncedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("sync patron: %v", err)
	}

	addCopy := func(barcode string) string {
		r, body := doJSON(t, http.MethodPost, "/api/v1/copies", map[string]string{
			"book_id": b.BookID, "barcode": barcode,
		}, true)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("add copy: %d %s", r.StatusCode, body)
		}
		var c struct {
			CopyID string `json:"copy_id"`
		}
		_ = json.Unmarshal(body, &c)
		if err := testBuses.Command.Dispatch(ctx, loanspub.SyncCopyStatus{
			CopyID: c.CopyID, Status: "available", SyncedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("sync copy: %v", err)
		}
		return c.CopyID
	}

	// Checkout 5 copies to reach limit, then 6th rejected.
	var firstLoanID string
	for i := 0; i < 5; i++ {
		cid := addCopy(fmt.Sprintf("BC-LIMIT-%d", i))
		r, body := doJSON(t, http.MethodPost, "/api/v1/loans", map[string]string{
			"patron_id": p.PatronID, "copy_id": cid,
		}, true)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("checkout %d: %d %s", i, r.StatusCode, body)
		}
		if i == 0 {
			var l struct {
				LoanID string `json:"loan_id"`
			}
			_ = json.Unmarshal(body, &l)
			firstLoanID = l.LoanID
		}
	}
	sixthCopy := addCopy("BC-LIMIT-6")
	resp, _ = doJSON(t, http.MethodPost, "/api/v1/loans", map[string]string{
		"patron_id": p.PatronID, "copy_id": sixthCopy,
	}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on max active loans, got %d", resp.StatusCode)
	}

	// Return first loan damaged + 3 days overdue.
	overdue := time.Now().UTC().Add(17 * 24 * time.Hour)
	resp, raw = doJSON(t, http.MethodPost, "/api/v1/loans/"+firstLoanID+"/return", map[string]any{
		"condition":   "damaged",
		"returned_at": overdue,
	}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("return damaged overdue: %d %s", resp.StatusCode, raw)
	}

	// Returning again rejected (409).
	resp, _ = doJSON(t, http.MethodPost, "/api/v1/loans/"+firstLoanID+"/return", map[string]any{
		"condition": "intact",
	}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on double return, got %d", resp.StatusCode)
	}

	// Verify both CopyReturnedDamaged and LoanLateFeeIncurred were written atomically into outbox_messages.
	var damagedCount, feeCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.outbox_messages WHERE convert_from(payload, 'UTF8') LIKE '%CopyReturnedDamaged%'`).Scan(&damagedCount); err != nil {
		t.Fatalf("query outbox damaged: %v", err)
	}
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.outbox_messages WHERE convert_from(payload, 'UTF8') LIKE '%LoanLateFeeIncurred%'`).Scan(&feeCount); err != nil {
		t.Fatalf("query outbox fee: %v", err)
	}
	if damagedCount < 1 || feeCount < 1 {
		t.Fatalf("expected both CopyReturnedDamaged (%d) and LoanLateFeeIncurred (%d) in outbox_messages", damagedCount, feeCount)
	}

	// Assess fine and verify double settlement rejected.
	if err := testBuses.Command.Dispatch(ctx, finespub.AssessLateFee{
		LoanID: firstLoanID, PatronID: p.PatronID, DaysOverdue: 3, AmountCents: 300, Currency: "USD", AssessedAt: overdue,
	}); err != nil {
		t.Fatalf("assess late fee: %v", err)
	}
	resp, raw = doJSON(t, http.MethodGet, "/api/v1/patrons/"+p.PatronID+"/fines", nil, true)
	var fines []finespub.FineView
	_ = json.Unmarshal(raw, &fines)
	if len(fines) != 1 || fines[0].AmountCents != 300 {
		t.Fatalf("expected 1 fine of 300 cents, got %+v", fines)
	}
	resp, _ = doJSON(t, http.MethodPost, "/api/v1/fines/"+fines[0].FineID+"/pay", map[string]string{}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pay fine: %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, http.MethodPost, "/api/v1/fines/"+fines[0].FineID+"/waive", map[string]string{"reason": "too late"}, true)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on waiving paid fine, got %d", resp.StatusCode)
	}

	// Silence unused import warning for catalogpub (used in full stack tests).
	_ = catalogpub.TopicCopyAdded
}
