//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgercmd "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	transfercmd "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest"
)

var (
	testDBURL         string
	testPool          *pgxpool.Pool
	testApp           *bootstrap.App
	testServer        *httptest.Server
	testBearerToken   = "test-bearer-token-iter11"
	testWebhookSecret = "test-webhook-secret-iter11"
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("treasury_ledger"),
		tcpostgres.WithUsername("treasury"),
		tcpostgres.WithPassword("treasury"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start postgres container: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = pgContainer.Terminate(ctx) }()

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintf(os.Stderr, "postgres connection string: %v\n", err)
		os.Exit(1)
	}
	testDBURL = dsn

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect postgres: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	testPool = pool

	if err := applyMigrations(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "apply migrations: %v\n", err)
		os.Exit(1)
	}

	kek := make([]byte, 32)
	if _, err := rand.Read(kek); err != nil {
		fmt.Fprintf(os.Stderr, "generate test kek: %v\n", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	app, err := bootstrap.NewApp(ctx, bootstrap.Config{
		DatabaseURL:       dsn,
		APIBearerToken:    testBearerToken,
		WebhookHMACSecret: testWebhookSecret,
		KEKID:             "test-kek-1",
		KEKKeyBase64:      base64.StdEncoding.EncodeToString(kek),
		Logger:            logger,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "bootstrap app: %v\n", err)
		os.Exit(1)
	}
	defer app.Close()
	testApp = app

	httpSrv, err := rest.NewHTTPServer(":0", app.CommandBus, app.QueryBus, testBearerToken, testWebhookSecret)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build http server: %v\n", err)
		os.Exit(1)
	}
	testServer = httptest.NewServer(httpSrv.Handler)
	defer testServer.Close()

	os.Exit(m.Run())
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	files := []string{
		"00001_infrastructure_encryption.sql",
		"00002_transfers_store.sql",
		"00003_ledger_store.sql",
	}
	for _, name := range files {
		raw, err := os.ReadFile(filepath.Join("..", "migrations", name))
		if err != nil {
			return err
		}
		sqlStr := string(raw)
		if idx := strings.Index(sqlStr, "-- +goose Down"); idx >= 0 {
			sqlStr = sqlStr[:idx]
		}
		if _, err := pool.Exec(ctx, sqlStr); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func doJSON(t *testing.T, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, testServer.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func TestTreasuryIntegration(t *testing.T) {
	ctx := context.Background()

	// 1. /healthz is public; protected routes require bearer token.
	status, _ := doJSON(t, http.MethodGet, "/healthz", "", nil)
	if status != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", status)
	}
	status, _ = doJSON(t, http.MethodGet, "/v1/accounts", "", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /v1/accounts, got %d", status)
	}

	// 2. Open two USD accounts and one EUR account.
	srcID := "22222222-2222-2222-2222-222222222201"
	dstID := "33333333-3333-3333-3333-333333333301"
	eurID := "44444444-4444-4444-4444-444444444401"
	for _, acct := range []map[string]any{
		{"account_id": srcID, "code": "1000-USD-IT", "name": "Operating USD", "account_type": "ASSET", "currency": "USD"},
		{"account_id": dstID, "code": "2000-USD-IT", "name": "Vendor Payable USD", "account_type": "LIABILITY", "currency": "USD"},
		{"account_id": eurID, "code": "1000-EUR-IT", "name": "Operating EUR", "account_type": "ASSET", "currency": "EUR"},
	} {
		st, body := doJSON(t, http.MethodPost, "/v1/accounts", testBearerToken, acct)
		if st != http.StatusCreated {
			t.Fatalf("open account failed: status=%d body=%s", st, string(body))
		}
	}

	// 3. Reject currency mismatch on transfer initiation.
	st, _ := doJSON(t, http.MethodPost, "/v1/transfers", testBearerToken, map[string]any{
		"transfer_id":            "11111111-1111-1111-1111-111111111199",
		"source_account_id":      srcID,
		"destination_account_id": eurID,
		"amount_cents":           1000,
		"currency":               "USD",
		"account_number":         "987654321012",
		"routing_number":         "021000021",
		"idempotency_key":        "idem-mismatch",
	})
	if st != http.StatusBadRequest {
		t.Fatalf("expected 400 on currency mismatch, got %d", st)
	}

	// 4. Initiate valid transfer and verify encrypted storage + masked read model.
	transferID := "11111111-1111-1111-1111-111111111101"
	rawAcct := "987654321099"
	rawRout := "021000088"
	st, body := doJSON(t, http.MethodPost, "/v1/transfers", testBearerToken, map[string]any{
		"transfer_id":            transferID,
		"source_account_id":      srcID,
		"destination_account_id": dstID,
		"amount_cents":           12500,
		"currency":               "USD",
		"account_number":         rawAcct,
		"routing_number":         rawRout,
		"idempotency_key":        "idem-it-1",
	})
	if st != http.StatusCreated {
		t.Fatalf("initiate transfer failed: status=%d body=%s", st, string(body))
	}
	if strings.Contains(string(body), rawAcct) || strings.Contains(string(body), rawRout) {
		t.Fatalf("plaintext banking details leaked in API response: %s", string(body))
	}

	// Verify NO plaintext in PostgreSQL transfers.events or transfers.transfer_views.
	var payloadBytes []byte
	if err := testPool.QueryRow(ctx, `SELECT payload FROM transfers.events WHERE stream_id = $1 AND event_type = 'TransferInitiated'`, transferID).Scan(&payloadBytes); err != nil {
		t.Fatalf("query events payload: %v", err)
	}
	if bytes.Contains(payloadBytes, []byte(rawAcct)) || bytes.Contains(payloadBytes, []byte(rawRout)) {
		t.Fatalf("plaintext banking details found in transfers.events payload!")
	}
	var maskedAcct, maskedRout string
	if err := testPool.QueryRow(ctx, `SELECT account_number_masked, routing_number_masked FROM transfers.transfer_views WHERE transfer_id = $1::uuid`, transferID).Scan(&maskedAcct, &maskedRout); err != nil {
		t.Fatalf("query transfer_views: %v", err)
	}
	if strings.Contains(maskedAcct, rawAcct) || strings.Contains(maskedRout, rawRout) {
		t.Fatalf("plaintext banking details found in transfer_views!")
	}

	// 5. Reject missing, malformed, and invalid webhook signatures.
	cbBytes, _ := json.Marshal(map[string]any{
		"transfer_id":        transferID,
		"provider_reference": "prov-it-1",
		"outcome":            "SETTLED",
	})
	for _, sig := range []string{"", "not-hex!!!", signBody("wrong-secret", cbBytes)} {
		req, _ := http.NewRequest(http.MethodPost, testServer.URL+"/webhooks/payment-provider/settlement", bytes.NewReader(cbBytes))
		req.Header.Set("Content-Type", "application/json")
		if sig != "" {
			req.Header.Set("X-Webhook-Signature", sig)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 for bad webhook sig %q, got %d", sig, resp.StatusCode)
		}
	}

	// 6. Valid signed settlement callback + idempotent duplicate.
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodPost, testServer.URL+"/webhooks/payment-provider/settlement", bytes.NewReader(cbBytes))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Webhook-Signature", signBody(testWebhookSecret, cbBytes))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("expected 202 for valid webhook call %d, got %d", i+1, resp.StatusCode)
		}
	}
	var settledCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM transfers.events WHERE stream_id = $1 AND event_type = 'TransferSettled'`, transferID).Scan(&settledCount); err != nil {
		t.Fatal(err)
	}
	if settledCount != 1 {
		t.Fatalf("expected exactly 1 TransferSettled event, got %d", settledCount)
	}

	// 7. Unknown transfer settlement callback -> 404.
	unknownCB, _ := json.Marshal(map[string]any{
		"transfer_id":        "99999999-9999-9999-9999-999999999999",
		"provider_reference": "prov-unknown",
		"outcome":            "SETTLED",
	})
	req, _ := http.NewRequest(http.MethodPost, testServer.URL+"/webhooks/payment-provider/settlement", bytes.NewReader(unknownCB))
	req.Header.Set("X-Webhook-Signature", signBody(testWebhookSecret, unknownCB))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown transfer webhook, got %d", resp.StatusCode)
	}

	// 8. Verify balanced ledger posting and idempotency via command bus.
	for i := 0; i < 2; i++ {
		if err := testApp.CommandBus.Dispatch(ctx, &ledgercmd.PostSettlementEntry{
			EntryId:           transferID,
			TransferId:        transferID,
			DebitAccountId:    srcID,
			CreditAccountId:   dstID,
			AmountCents:       12500,
			Currency:          "USD",
			ProviderReference: "prov-it-1",
		}); err != nil {
			t.Fatalf("post settlement entry attempt %d failed: %v", i+1, err)
		}
	}
	var srcBal, dstBal int64
	if err := testPool.QueryRow(ctx, `SELECT balance_cents FROM ledger.account_balances WHERE account_id = $1::uuid`, srcID).Scan(&srcBal); err != nil {
		t.Fatal(err)
	}
	if err := testPool.QueryRow(ctx, `SELECT balance_cents FROM ledger.account_balances WHERE account_id = $1::uuid`, dstID).Scan(&dstBal); err != nil {
		t.Fatal(err)
	}
	if srcBal != -12500 || dstBal != 12500 {
		t.Fatalf("expected balanced -12500/+12500, got %d / %d", srcBal, dstBal)
	}

	// 9. Failed transfer cannot be settled later.
	failedID := "11111111-1111-1111-1111-111111111102"
	if err := testApp.CommandBus.Dispatch(ctx, &transfercmd.InitiateTransfer{
		TransferId:           failedID,
		SourceAccountId:      srcID,
		DestinationAccountId: dstID,
		AmountCents:          500,
		Currency:             "USD",
		AccountNumber:        "555566667777",
		RoutingNumber:        "021000021",
		IdempotencyKey:       "idem-fail-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := testApp.CommandBus.Dispatch(ctx, &transfercmd.RecordSettlementCallback{
		TransferId:        failedID,
		ProviderReference: "prov-fail-1",
		Outcome:           "FAILED",
		Reason:            "declined",
	}); err != nil {
		t.Fatal(err)
	}
	lateCB, _ := json.Marshal(map[string]any{
		"transfer_id":        failedID,
		"provider_reference": "prov-late",
		"outcome":            "SETTLED",
	})
	req, _ = http.NewRequest(http.MethodPost, testServer.URL+"/webhooks/payment-provider/settlement", bytes.NewReader(lateCB))
	req.Header.Set("X-Webhook-Signature", signBody(testWebhookSecret, lateCB))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 settling already-failed transfer, got %d", resp.StatusCode)
	}
	_ = time.Second
}
