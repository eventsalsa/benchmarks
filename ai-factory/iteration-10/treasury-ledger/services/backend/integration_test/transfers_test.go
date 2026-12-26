//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5"

	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferreact "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

func TestTransfers_EncryptionSnapshotOutboxAndErasure(t *testing.T) {
	app := newTestApp(t)
	ctx := context.Background()

	tid := uuid.NewV7().String()
	cid := uuid.NewV7().String()
	rawAcct := "9876-5432-1098"
	rawName := "Secret Beneficiary Corp"
	rawRoute := "021000021"

	// 1. Initiate transfer.
	err := app.CmdBus.Dispatch(ctx, cmdv1.InitiateTransfer{
		TransferID:               tid,
		CustomerID:               cid,
		SourceAccountID:          "acct-treasury-usd",
		DestinationAccountID:     "acct-vendor-usd",
		AmountMinor:              150000,
		Currency:                 "USD",
		BeneficiaryName:          rawName,
		BeneficiaryAccountNumber: rawAcct,
		BeneficiaryRoutingNumber: rawRoute,
		IdempotencyKey:           "idem-pg-test-1",
		InitiatedAt:              time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("initiate transfer: %v", err)
	}

	// 2. Verify plaintext PII is NEVER stored in transfers.events payload.
	var rawPayload string
	if err := app.Pool.QueryRow(ctx, `SELECT payload::text FROM transfers.events WHERE stream_id = $1 LIMIT 1`, tid).Scan(&rawPayload); err != nil {
		t.Fatalf("query raw event payload: %v", err)
	}
	if strings.Contains(rawPayload, rawAcct) || strings.Contains(rawPayload, rawName) || strings.Contains(rawPayload, rawRoute) {
		t.Fatalf("plaintext banking details leaked in transfers.events payload: %s", rawPayload)
	}

	// 3. Verify duplicate idempotency key across distinct transfer_id is rejected.
	err = app.CmdBus.Dispatch(ctx, cmdv1.InitiateTransfer{
		TransferID:               uuid.NewV7().String(),
		CustomerID:               cid,
		SourceAccountID:          "acct-treasury-usd",
		DestinationAccountID:     "acct-vendor-usd",
		AmountMinor:              150000,
		Currency:                 "USD",
		BeneficiaryName:          rawName,
		BeneficiaryAccountNumber: rawAcct,
		BeneficiaryRoutingNumber: rawRoute,
		IdempotencyKey:           "idem-pg-test-1",
		InitiatedAt:              time.Now().UTC(),
	})
	if !errors.Is(err, public.ErrDuplicateIdempotencyKey) {
		t.Fatalf("expected ErrDuplicateIdempotencyKey, got %v", err)
	}

	// 4. Verify blind-index lookup returns decrypted summary.
	items, err := query.Execute[[]qv1.TransferSummary](ctx, app.QueryBus, qv1.ListTransfers{AccountNumber: " 9876 5432 1098 "})
	if err != nil {
		t.Fatalf("list transfers by blind index: %v", err)
	}
	if len(items) != 1 || items[0].TransferID != tid || items[0].BeneficiaryAccountNumber != rawAcct {
		t.Fatalf("unexpected blind-index lookup result: %+v", items)
	}

	// 5. Erasure on non-terminal transfer must be rejected.
	if err := app.CmdBus.Dispatch(ctx, cmdv1.EraseTransferBankingDetails{TransferID: tid, ErasedAt: time.Now().UTC()}); !errors.Is(err, public.ErrInvalidTransferState) {
		t.Fatalf("expected ErrInvalidTransferState erasing initiated transfer, got %v", err)
	}

	// 6. Submit transfer (event #2).
	if err := app.CmdBus.Dispatch(ctx, cmdv1.MarkTransferSubmitted{
		TransferID:        tid,
		ProviderReference: "prov-123",
		SubmittedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("mark submitted: %v", err)
	}

	// 7. Settle via signed webhook handler (event #3 -> triggers encrypted snapshot!).
	whHandler := httpdelivery.NewWebhookHandler(app.CmdBus, testWebhookSec)
	body, _ := json.Marshal(map[string]string{
		"event":              "transfer.settled",
		"transfer_id":        tid,
		"provider_reference": "prov-123",
		"occurred_at":        time.Now().UTC().Format(time.RFC3339),
	})

	// 7a. Invalid signature -> 401.
	badReq := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(body))
	badReq.Header.Set(httpdelivery.HeaderProviderTimestamp, "1700000000")
	badReq.Header.Set(httpdelivery.HeaderProviderSignature, "sha256=deadbeef")
	badRW := httptest.NewRecorder()
	whHandler.ServeHTTP(badRW, badReq)
	if badRW.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad/stale webhook, got %d", badRW.Code)
	}

	// 7b. Valid signature -> 200.
	tsH, sigH := signWebhookBody(testWebhookSec, time.Now(), body)
	okReq := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(body))
	okReq.Header.Set(httpdelivery.HeaderProviderTimestamp, tsH)
	okReq.Header.Set(httpdelivery.HeaderProviderSignature, sigH)
	okRW := httptest.NewRecorder()
	whHandler.ServeHTTP(okRW, okReq)
	if okRW.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid webhook, got %d: %s", okRW.Code, okRW.Body.String())
	}

	// 7c. Conflicting failure webhook on settled transfer -> 409.
	failBody, _ := json.Marshal(map[string]string{
		"event":       "transfer.failed",
		"transfer_id": tid,
		"reason":      "late failure",
	})
	ftsH, fsigH := signWebhookBody(testWebhookSec, time.Now(), failBody)
	failReq := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(failBody))
	failReq.Header.Set(httpdelivery.HeaderProviderTimestamp, ftsH)
	failReq.Header.Set(httpdelivery.HeaderProviderSignature, fsigH)
	failRW := httptest.NewRecorder()
	whHandler.ServeHTTP(failRW, failReq)
	if failRW.Code != http.StatusConflict {
		t.Fatalf("expected 409 for conflicting failure webhook, got %d", failRW.Code)
	}

	// 8. Verify encrypted snapshot exists at version 3 and contains no plaintext.
	var snapCount int
	var snapPayload []byte
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers.snapshots WHERE stream_id = $1`, tid).Scan(&snapCount); err != nil {
		t.Fatalf("count snapshot: %v", err)
	}
	if snapCount != 1 {
		t.Fatalf("expected 1 snapshot after 3 events, got %d", snapCount)
	}
	if err := app.Pool.QueryRow(ctx, `SELECT payload FROM transfers.snapshots WHERE stream_id = $1 LIMIT 1`, tid).Scan(&snapPayload); err != nil {
		t.Fatalf("query snapshot payload: %v", err)
	}
	if bytes.Contains(snapPayload, []byte(rawAcct)) || bytes.Contains(snapPayload, []byte(rawName)) {
		t.Fatalf("plaintext PII leaked inside transfer snapshot")
	}

	// 9. Verify SettlementOutboxReactor writes ALL THREE outbox messages atomically inside one pgx.Tx.
	tStore := transferpersist.NewEventStore()
	tx, err := app.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	stream, err := tStore.ReadStream(ctx, tx, transferpersist.StreamTypeTransfer, tid, nil, nil)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("read stream: %v", err)
	}
	settledPE := stream.Events[len(stream.Events)-1]
	reactor := transferreact.NewSettlementOutboxReactor(app.Crypto.RedactedCodec, watermill.NopLogger{})
	if err := reactor.React(ctx, tx, settledPE); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("SettlementOutboxReactor.React: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit outbox tx: %v", err)
	}
	var outboxCount int
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.outbox_messages`).Scan(&outboxCount); err != nil {
		t.Fatalf("count outbox_messages: %v", err)
	}
	if outboxCount != 3 {
		t.Fatalf("expected exactly 3 atomic outbox messages (v1 contract + v2 contract + notification cmd), got %d", outboxCount)
	}

	// 10. Erase banking details -> destroys DEK, leaves tombstone, deletes snapshot, scrubs summary.
	if err := app.CmdBus.Dispatch(ctx, cmdv1.EraseTransferBankingDetails{TransferID: tid, ErasedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("erase banking details: %v", err)
	}

	var keyCount, tombstoneCount, postEraseSnap int
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`, transferpersist.BankingKeyScope, tid).Scan(&keyCount); err != nil {
		t.Fatalf("query keyCount: %v", err)
	}
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = $1 AND scope_id = $2`, transferpersist.BankingKeyScope, tid).Scan(&tombstoneCount); err != nil {
		t.Fatalf("query tombstoneCount: %v", err)
	}
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers.snapshots WHERE stream_id = $1`, tid).Scan(&postEraseSnap); err != nil {
		t.Fatalf("query postEraseSnap: %v", err)
	}
	if keyCount != 0 || tombstoneCount != 1 || postEraseSnap != 0 {
		t.Fatalf("expected keyCount=0 tombstoneCount=1 postEraseSnap=0, got %d/%d/%d", keyCount, tombstoneCount, postEraseSnap)
	}

	// Reading erased transfer still succeeds with redacted fields and null blind index.
	summary, err := query.Execute[qv1.TransferSummary](ctx, app.QueryBus, qv1.GetTransfer{TransferID: tid})
	if err != nil {
		t.Fatalf("get erased transfer: %v", err)
	}
	if !summary.BankingDetailsErased || summary.BeneficiaryAccountNumber != "" || summary.BeneficiaryName != "" {
		t.Fatalf("expected erased summary with empty PII, got %+v", summary)
	}
	var bidxIsNull bool
	if err := app.Pool.QueryRow(ctx, `SELECT account_number_bidx IS NULL FROM transfers.transfer_summaries WHERE transfer_id = $1`, tid).Scan(&bidxIsNull); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("check bidx null: %v", err)
	}
	if !bidxIsNull {
		t.Fatalf("expected account_number_bidx to be NULL after erasure")
	}
}
