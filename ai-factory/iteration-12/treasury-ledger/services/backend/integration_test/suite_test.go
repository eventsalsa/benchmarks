//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
)

func testApp(t *testing.T) *bootstrap.App {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://treasury:treasury@127.0.0.1:18501/treasury_ledger?sslmode=disable"
	}
	cfg := bootstrap.Config{
		HTTPAddr:             ":0",
		DatabaseURL:          dsn,
		NATSURL:              "nats://127.0.0.1:18502",
		APIAuthToken:         "it-operator-token",
		PaymentWebhookSecret: "it-webhook-secret",
		KEKID:                "it-kek-v1",
		KEKBase64:            base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")),
	}
	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, cfg)
	if err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(app.Pool.Close)
	resetDB(t, app.Pool)
	return app
}

func resetDB(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		"TRUNCATE transfers.transfer_views, transfers.snapshots, transfers.stream_heads, transfers.events RESTART IDENTITY CASCADE",
		"TRUNCATE ledger.ledger_entries, ledger.account_balances, ledger.snapshots, ledger.stream_heads, ledger.events RESTART IDENTITY CASCADE",
		"TRUNCATE infrastructure.encryption_keys, infrastructure.encryption_keys_tombstones CASCADE",
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("resetDB %q: %v", s, err)
		}
	}
}

func TestEncryptionAtRestAndBalancedLedgerPosting(t *testing.T) {
	app := testApp(t)
	ctx := context.Background()
	now := time.Now().UTC()

	canaryAcctNum := "9988776655443322"
	canaryRouting := "021000021999"

	srcID := uuid.NewV7().String()
	dstID := uuid.NewV7().String()
	trID := uuid.NewV7().String()

	// Open source and destination accounts.
	for _, accID := range []string{srcID, dstID} {
		err := app.LedgerCmd.Dispatch(ctx, &ledgercommandsv1.OpenAccount{
			AccountId:     accID,
			OwnerName:     "Treasury Test",
			Currency:      "USD",
			AccountNumber: canaryAcctNum,
			RoutingNumber: canaryRouting,
			OpenedAt:      timestamppb.New(now),
		})
		if err != nil {
			t.Fatalf("OpenAccount %s: %v", accID, err)
		}
	}

	// Initiate transfer.
	err := app.TransfersCmd.Dispatch(ctx, &transferscommandsv1.InitiateTransfer{
		TransferId:           trID,
		SourceAccountId:      srcID,
		DestinationAccountId: dstID,
		AmountCents:          12500,
		Currency:             "USD",
		AccountNumber:        canaryAcctNum,
		RoutingNumber:        canaryRouting,
		ExternalReference:    "it-ref-" + trID,
		InitiatedAt:          timestamppb.New(now),
	})
	if err != nil {
		t.Fatalf("InitiateTransfer: %v", err)
	}

	// Verify masked last4 on query views.
	tv, err := query.Execute[*transfersqueriesv1.TransferView](ctx, app.TransfersQry, &transfersqueriesv1.GetTransfer{TransferId: trID})
	if err != nil {
		t.Fatalf("GetTransfer: %v", err)
	}
	if tv.GetAccountLast4() != "****3322" {
		t.Fatalf("got account_last4=%q, want ****3322", tv.GetAccountLast4())
	}

	// Settle transfer and verify duplicate idempotency.
	for i := 0; i < 2; i++ {
		err = app.TransfersCmd.Dispatch(ctx, &transferscommandsv1.RecordSettlement{
			TransferId:      trID,
			ProviderEventId: "prov-it-1",
			SettledAt:       timestamppb.New(now.Add(time.Second)),
		})
		if err != nil {
			t.Fatalf("RecordSettlement attempt %d: %v", i+1, err)
		}
	}

	var settledCount int
	if err := app.Pool.QueryRow(ctx, `SELECT count(*) FROM transfers.events WHERE stream_id = $1 AND event_type = 'TransferSettled'`, trID).Scan(&settledCount); err != nil {
		t.Fatalf("count settled events: %v", err)
	}
	if settledCount != 1 {
		t.Fatalf("expected 1 TransferSettled event, got %d", settledCount)
	}

	// Post balanced ledger entry twice (verify idempotency + sum == 0).
	for i := 0; i < 2; i++ {
		err = app.LedgerCmd.Dispatch(ctx, ledgerdomain.PostTransferEntry{
			EntryID:              trID,
			TransferID:           trID,
			SourceAccountID:      srcID,
			DestinationAccountID: dstID,
			AmountCents:          12500,
			Currency:             "USD",
			PostedAt:             now.Add(2 * time.Second),
		})
		if err != nil {
			t.Fatalf("PostTransferEntry attempt %d: %v", i+1, err)
		}
	}

	var sum int64
	var legs int
	if err := app.Pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(amount_cents), 0) FROM ledger.ledger_entries WHERE transfer_id = $1`, trID).Scan(&legs, &sum); err != nil {
		t.Fatalf("sum ledger entries: %v", err)
	}
	if legs != 2 || sum != 0 {
		t.Fatalf("expected 2 balanced legs summing to 0, got legs=%d sum=%d", legs, sum)
	}

	srcView, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, app.LedgerQry, &ledgerqueriesv1.GetAccount{AccountId: srcID})
	if err != nil {
		t.Fatalf("get src account: %v", err)
	}
	dstView, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, app.LedgerQry, &ledgerqueriesv1.GetAccount{AccountId: dstID})
	if err != nil {
		t.Fatalf("get dst account: %v", err)
	}
	if srcView.GetBalanceCents() != -12500 || dstView.GetBalanceCents() != 12500 {
		t.Fatalf("unexpected balances: src=%d dst=%d", srcView.GetBalanceCents(), dstView.GetBalanceCents())
	}

	// Encryption canary check: ZERO plaintext occurrences in PostgreSQL events/snapshots.
	for _, q := range []string{
		`SELECT payload FROM transfers.events`,
		`SELECT payload FROM transfers.snapshots`,
		`SELECT payload FROM ledger.events`,
		`SELECT payload FROM ledger.snapshots`,
	} {
		rows, err := app.Pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("canary query %q: %v", q, err)
		}
		for rows.Next() {
			var payload []byte
			if err := rows.Scan(&payload); err != nil {
				rows.Close()
				t.Fatalf("scan payload: %v", err)
			}
			if bytes.Contains(payload, []byte(canaryAcctNum)) || bytes.Contains(payload, []byte(canaryRouting)) {
				rows.Close()
				t.Fatalf("PLAINTEXT BANKING DETAIL LEAKED in query %s", q)
			}
		}
		rows.Close()
	}
}
