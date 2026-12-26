//go:build integration

package integration_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/bootstrap"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

var (
	testDBURL         string
	testKEKKey        = []byte("0123456789abcdef0123456789abcdef") // 32 bytes
	testBlindSecret   = []byte("test-blind-index-secret-key-1234")
	testWebhookSec    = []byte("test-webhook-secret-key-56789012")
	testOperatorTok   = "test-operator-token"
	testControlTok    = "test-controller-token"
	testComplianceTok = "test-compliance-token"
	testAuditorTok    = "test-auditor-token"
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pgC, err := tcpostgres.Run(
		ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("treasury"),
		tcpostgres.WithUsername("treasury"),
		tcpostgres.WithPassword("treasury"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}

	connStr, err := pgC.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = pgC.Terminate(ctx)
		log.Fatalf("get postgres connection string: %v", err)
	}
	testDBURL = connStr

	code := m.Run()
	if err := pgC.Terminate(ctx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}
	os.Exit(code)
}

func newTestConfig() bootstrap.Config {
	return bootstrap.Config{
		DatabaseURL:            testDBURL,
		KEKID:                  "kek-test-v1",
		KEKKey:                 testKEKKey,
		BlindIndexSecret:       testBlindSecret,
		WebhookSecret:          testWebhookSec,
		OperatorToken:          testOperatorTok,
		ControllerToken:        testControlTok,
		ComplianceOfficerToken: testComplianceTok,
		AuditorToken:           testAuditorTok,
		MaxPoolConns:           20,
	}
}

func newTestApp(t *testing.T) *bootstrap.App {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	app, err := bootstrap.NewApp(ctx, newTestConfig(), true)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { app.Close() })
	resetDB(t, app)
	return app
}

func resetDB(t *testing.T, app *bootstrap.App) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Truncate outbox_offsets before outbox_messages per watermill-sql/v4 guidelines.
	stmts := []string{
		`TRUNCATE TABLE infrastructure.outbox_offsets, infrastructure.outbox_messages RESTART IDENTITY`,
		`TRUNCATE TABLE infrastructure.encryption_keys_tombstones, infrastructure.encryption_keys`,
		`TRUNCATE TABLE transfers.transfer_audit_log, transfers.transfer_summaries, transfers.transfer_idempotency_keys, transfers.snapshots, transfers.stream_heads, transfers.events RESTART IDENTITY`,
		`TRUNCATE TABLE transfers.consumer_checkpoints, transfers.consumer_assignments, transfers.consumer_leader_leases, transfers.consumer_instances`,
		`TRUNCATE TABLE ledger.compliance_reviews, ledger.journal_entries, ledger.account_balance_entries, ledger.account_balances, ledger.snapshots, ledger.stream_heads, ledger.events RESTART IDENTITY`,
		`TRUNCATE TABLE ledger.consumer_checkpoints, ledger.consumer_assignments, ledger.consumer_leader_leases, ledger.consumer_instances`,
	}
	for _, s := range stmts {
		if _, err := app.Pool.Exec(ctx, s); err != nil {
			t.Fatalf("resetDB failed on %s: %v", s, err)
		}
	}
}

func newTestTokens() *httpdelivery.SecurityHandler {
	return httpdelivery.NewSecurityHandler([]httpdelivery.TokenRecord{
		{Token: testOperatorTok, Subject: "op", Roles: []httpdelivery.Role{httpdelivery.RoleTreasuryOperator}},
		{Token: testControlTok, Subject: "ctrl", Roles: []httpdelivery.Role{httpdelivery.RoleFinanceController}},
		{Token: testComplianceTok, Subject: "comp", Roles: []httpdelivery.Role{httpdelivery.RoleComplianceOfficer}},
		{Token: testAuditorTok, Subject: "aud", Roles: []httpdelivery.Role{httpdelivery.RoleAuditor}},
	})
}

func signWebhookBody(secret []byte, ts time.Time, body []byte) (string, string) {
	tsHeader := strconv.FormatInt(ts.UTC().Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(tsHeader))
	mac.Write([]byte("."))
	mac.Write(body)
	return tsHeader, fmt.Sprintf("sha256=%s", hex.EncodeToString(mac.Sum(nil)))
}
