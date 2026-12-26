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
	"sync"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	ledgerdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgerpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgercmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/gateways"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/subscribers"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

func TestGateways_IdempotencyHeaderAndNonPII(t *testing.T) {
	var gotIdemHeader string
	var gotPayout gateways.SubmitPayoutRequest
	var gotNotif gateways.NotificationRequest

	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/payouts":
			gotIdemHeader = r.Header.Get("Idempotency-Key")
			_ = json.NewDecoder(r.Body).Decode(&gotPayout)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"provider_reference":"prov-hdr-1"}`))
		case "/notifications":
			_ = json.NewDecoder(r.Body).Decode(&gotNotif)
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer stub.Close()

	provider := gateways.NewPaymentProviderClient(stub.URL, stub.Client())
	ref, err := provider.SubmitPayout(context.Background(), gateways.SubmitPayoutRequest{
		TransferID:           "tx-1",
		IdempotencyKey:       "tx-1",
		AmountMinor:          1000,
		Currency:             "USD",
		SourceAccountID:      "src",
		DestinationAccountID: "dst",
	})
	if err != nil || ref != "prov-hdr-1" || gotIdemHeader != "tx-1" || gotPayout.IdempotencyKey != "tx-1" {
		t.Fatalf("unexpected payout result: ref=%q hdr=%q req=%+v err=%v", ref, gotIdemHeader, gotPayout, err)
	}

	notif := gateways.NewNotificationGatewayClient(stub.URL, stub.Client())
	if err := notif.SendNotification(context.Background(), gateways.NotificationRequest{
		TransferID: "tx-1",
		CustomerID: "cust-1",
		Kind:       "transfer_settled",
	}); err != nil {
		t.Fatalf("send notification: %v", err)
	}
	if gotNotif.TransferID != "tx-1" || gotNotif.Kind != "transfer_settled" {
		t.Fatalf("unexpected notification payload: %+v", gotNotif)
	}
}

func TestSubscribers_PermanentDecodeErrorsAndRejectionsPropagate(t *testing.T) {
	app := newTestApp(t)

	notifySub := transfersub.NewNotifyCustomerSubscriber(app.CmdBus)
	if err := notifySub(message.NewMessage("m1", []byte("{not-json"))); !failure.IsPermanent(err) {
		t.Fatalf("expected failure.Permanent for invalid notify JSON, got %v", err)
	}
	if err := notifySub(message.NewMessage("m2", []byte(`{"transfer_id":""}`))); !failure.IsPermanent(err) {
		t.Fatalf("expected failure.Permanent for missing transfer_id, got %v", err)
	}
	nonExistent := uuid.NewV7().String()
	if err := notifySub(message.NewMessage("m3", []byte(`{"transfer_id":"`+nonExistent+`"}`))); !command.IsRejected(err) {
		t.Fatalf("expected command.IsRejected to propagate to DLQ filter, got %v", err)
	}

	ledgerSub := ledgersub.NewTransferSettledSubscriber(app.CmdBus)
	if err := ledgerSub(message.NewMessage("m4", []byte("<<<corrupt-proto>>>"))); !failure.IsPermanent(err) {
		t.Fatalf("expected failure.Permanent for corrupt protobuf, got %v", err)
	}
}

func TestHTTPErrors_DecodeValidateWebhookAndNotFound(t *testing.T) {
	app := newTestApp(t)
	srv, err := httpdelivery.NewHTTPHandler(app.CmdBus, app.QueryBus, newTestTokens(), testWebhookSec, nil)
	if err != nil {
		t.Fatalf("build http handler: %v", err)
	}

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		token  string
		want   int
	}{
		{"malformed json body", http.MethodPost, "/api/v1/transfers", "{bad", testOperatorTok, http.StatusBadRequest},
		{"empty body", http.MethodPost, "/api/v1/transfers", "", testOperatorTok, http.StatusBadRequest},
		{"missing required fields", http.MethodPost, "/api/v1/transfers", "{}", testOperatorTok, http.StatusBadRequest},
		{"invalid path uuid", http.MethodGet, "/api/v1/transfers/not-a-uuid", "", testOperatorTok, http.StatusBadRequest},
		{"invalid query uuid", http.MethodGet, "/api/v1/transfers?customer_id=bad", "", testOperatorTok, http.StatusBadRequest},
		{"out of range limit", http.MethodGet, "/api/v1/transfers?limit=201", "", testOperatorTok, http.StatusBadRequest},
		{"invalid ledger path uuid", http.MethodPost, "/api/v1/ledger/entries/not-a-uuid/reverse", `{"reason":"x"}`, testControlTok, http.StatusBadRequest},
		{"unknown route returns json 404", http.MethodGet, "/api/v1/nonexistent", "", testOperatorTok, http.StatusNotFound},
		{"wrong method returns json 405", http.MethodPut, "/api/v1/transfers/11111111-1111-4111-8111-111111111111", "", testOperatorTok, http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rw := httptest.NewRecorder()
			srv.ServeHTTP(rw, req)
			if rw.Code != tc.want {
				t.Fatalf("expected %d, got %d body=%s", tc.want, rw.Code, rw.Body.String())
			}
			if !strings.Contains(rw.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("expected JSON content type, got %q", rw.Header().Get("Content-Type"))
			}
		})
	}

	// Empty transfer_id in signed webhook returns 400 (not 500).
	whBody := []byte(`{"event":"transfer.settled","transfer_id":"","provider_reference":"p"}`)
	tsH, sigH := signWebhookBody(testWebhookSec, time.Now(), whBody)
	whReq := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(whBody))
	whReq.Header.Set(httpdelivery.HeaderProviderTimestamp, tsH)
	whReq.Header.Set(httpdelivery.HeaderProviderSignature, sigH)
	whRW := httptest.NewRecorder()
	srv.ServeHTTP(whRW, whReq)
	if whRW.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty webhook transfer_id, got %d: %s", whRW.Code, whRW.Body.String())
	}

	// Bare hex signature without sha256= prefix returns 401.
	bareReq := httptest.NewRequest(http.MethodPost, "/webhooks/payment-provider", bytes.NewReader(whBody))
	bareReq.Header.Set(httpdelivery.HeaderProviderTimestamp, tsH)
	bareReq.Header.Set(httpdelivery.HeaderProviderSignature, strings.TrimPrefix(sigH, "sha256="))
	bareRW := httptest.NewRecorder()
	srv.ServeHTTP(bareRW, bareReq)
	if bareRW.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for missing sha256= prefix, got %d", bareRW.Code)
	}
}

func TestTransfers_ConcurrentDuplicateInitiateIsIdempotent(t *testing.T) {
	app := newTestApp(t)
	srv, err := httpdelivery.NewHTTPHandler(app.CmdBus, app.QueryBus, newTestTokens(), testWebhookSec, nil)
	if err != nil {
		t.Fatalf("build http handler: %v", err)
	}

	tid := uuid.NewV7().String()
	cid := uuid.NewV7().String()
	payload := `{"transfer_id":"` + tid + `","customer_id":"` + cid + `","source_account_id":"src","destination_account_id":"dst","amount_minor":500,"currency":"USD","beneficiary_name":"N","beneficiary_account_number":"123","beneficiary_routing_number":"021","idempotency_key":"race-idem-1"}`

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/transfers", strings.NewReader(payload))
			req.Header.Set("Authorization", "Bearer "+testOperatorTok)
			req.Header.Set("Content-Type", "application/json")
			rw := httptest.NewRecorder()
			srv.ServeHTTP(rw, req)
			codes[idx] = rw.Code
		}(i)
	}
	wg.Wait()

	for i, c := range codes {
		if c != http.StatusAccepted {
			t.Fatalf("expected all concurrent duplicate Initiates to return 202, got codes=%v (idx %d was %d)", codes, i, c)
		}
	}

	// Concurrent InitiateTransfer with same transfer_id and DIFFERING idempotency_keys:
	// exactly 1 returns 202 and all others return 409 (never 500).
	tid2 := uuid.NewV7().String()
	diffCodes := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			key := "diff-race-" + uuid.NewV7().String()
			body := `{"transfer_id":"` + tid2 + `","customer_id":"` + cid + `","source_account_id":"src","destination_account_id":"dst","amount_minor":500,"currency":"USD","beneficiary_name":"N","beneficiary_account_number":"123","beneficiary_routing_number":"021","idempotency_key":"` + key + `"}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/transfers", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+testOperatorTok)
			req.Header.Set("Content-Type", "application/json")
			rw := httptest.NewRecorder()
			srv.ServeHTTP(rw, req)
			diffCodes[idx] = rw.Code
		}(i)
	}
	wg.Wait()

	var count202, count409 int
	for _, c := range diffCodes {
		switch c {
		case http.StatusAccepted:
			count202++
		case http.StatusConflict:
			count409++
		default:
			t.Fatalf("expected only 202 or 409 for concurrent differing idempotency_keys on same transfer_id, got codes=%v", diffCodes)
		}
	}
	if count202 != 1 || count409 != n-1 {
		t.Fatalf("expected 1x202 and %dx409, got %dx202 and %dx409 (%v)", n-1, count202, count409, diffCodes)
	}
}

func TestTransfers_PostErasureReplayAndAsyncProjections(t *testing.T) {
	app := newTestApp(t)
	ctx := context.Background()

	tid := uuid.NewV7().String()
	cid := uuid.NewV7().String()
	if err := app.CmdBus.Dispatch(ctx, cmdv1.InitiateTransfer{
		TransferID:               tid,
		CustomerID:               cid,
		SourceAccountID:          "src",
		DestinationAccountID:     "dst",
		AmountMinor:              2500,
		Currency:                 "EUR",
		BeneficiaryName:          "Erase Me",
		BeneficiaryAccountNumber: "DE89370400440532013000",
		BeneficiaryRoutingNumber: "COBADEFFXXX",
		IdempotencyKey:           "erase-replay-1",
		InitiatedAt:              time.Now().UTC(),
	}); err != nil {
		t.Fatalf("initiate: %v", err)
	}
	if err := app.CmdBus.Dispatch(ctx, cmdv1.CancelTransfer{
		TransferID: tid, Reason: "test", CancelledAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := app.CmdBus.Dispatch(ctx, cmdv1.EraseTransferBankingDetails{
		TransferID: tid, ErasedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("erase: %v", err)
	}

	// Post-erasure direct event-store replay with encrypted codec yields redacted zero values.
	tStore := transferpersist.NewEventStore()
	tCodec := transferpersist.NewEventCodec(app.Crypto.CustomCodec, app.Crypto.Envelope, app.Crypto.KeyStore)
	err := cqrspostgres.InReadTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		stream, err := tStore.ReadStream(ctx, tx, transferpersist.StreamTypeTransfer, tid, nil, nil)
		if err != nil {
			return err
		}
		decoded, err := tCodec.Decode(ctx, tx, stream.Events)
		if err != nil {
			return err
		}
		initEv := decoded[0].(eventsv1.TransferInitiated)
		if initEv.BeneficiaryName != "" || initEv.BeneficiaryAccountNumber != "" || initEv.BeneficiaryRoutingNumber != "" {
			t.Fatalf("expected redacted zero values on post-erasure replay, got %+v", initEv)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("post-erasure replay failed: %v", err)
	}

	// Async projection TransferAuditLogProjection handles redacted stream without touching KMS.
	auditProj := transferproj.NewTransferAuditLogProjection(app.Crypto.RedactedCodec)
	tx, err := app.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	stream, err := tStore.ReadStream(ctx, tx, transferpersist.StreamTypeTransfer, tid, nil, nil)
	if err != nil {
		_ = tx.Rollback(ctx)
		t.Fatalf("read stream: %v", err)
	}
	for _, pe := range stream.Events {
		if err := auditProj.Handle(ctx, tx, pe); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("audit projection handle: %v", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit audit tx: %v", err)
	}
	var auditCount int
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers.transfer_audit_log WHERE transfer_id = $1`, tid).Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("expected 3 audit entries, got %d err=%v", auditCount, err)
	}

	// Post-erasure CreateKey on destroyed scope fails with ErrKeyDestroyed.
	err = cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := app.Crypto.KeyStore.CreateKey(ctx, tx, transferpersist.BankingKeyScope, tid)
		return err
	})
	if !errors.Is(err, public.ErrBankingDetailsDestroyed) && !strings.Contains(err.Error(), "destroyed") {
		t.Fatalf("expected destroyed key error on CreateKey after erasure, got %v", err)
	}

	// Async projection JournalEntriesProjection populates ledger.journal_entries from real ledger.events.
	lid := uuid.NewV7()
	lEntryID := ledgerdomain.EntryIDForTransfer(lid).String()
	if err := app.CmdBus.Dispatch(ctx, ledgercmdv1.PostSettlementEntry{
		EntryID:              lEntryID,
		TransferID:           lid.String(),
		SourceAccountID:      "src-proj",
		DestinationAccountID: "dst-proj",
		AmountMinor:          1200,
		Currency:             "USD",
		ProviderReference:    "prov-proj",
		PostedAt:             time.Now().UTC(),
	}); err != nil {
		t.Fatalf("post settlement entry for projection test: %v", err)
	}
	lStore := ledgerpersist.NewEventStore()
	lProj := ledgerproj.NewJournalEntriesProjection()
	if err := cqrspostgres.InTx(ctx, app.Pool, func(ctx context.Context, tx pgx.Tx) error {
		st, err := lStore.ReadStream(ctx, tx, ledgerpersist.StreamTypeJournalEntry, lEntryID, nil, nil)
		if err != nil {
			return err
		}
		for _, pe := range st.Events {
			if err := lProj.Handle(ctx, tx, pe); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("journal entries projection handle: %v", err)
	}
	var jeCount int
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM ledger.journal_entries WHERE entry_id = $1 AND status = 'posted'`, lEntryID).Scan(&jeCount); err != nil || jeCount != 1 {
		t.Fatalf("expected 1 posted journal_entries row, got %d err=%v", jeCount, err)
	}
}
