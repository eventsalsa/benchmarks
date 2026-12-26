//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgerpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgersub "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	ledgerqv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferreact "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	transfersv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/events/v2"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

func TestWave2_V1ToV2UpcastAndHighValueComplianceReview(t *testing.T) {
	app := newTestApp(t)
	ctx := context.Background()

	// 1. Real DB-backed historical TransferSettled v1 event inserted directly into PostgreSQL
	//    transfers.events reads back via EventStore.ReadStream, upcasts cleanly to v2 with
	//    WIRE / legacy-v1 defaults, and emits all 3 outbox messages via SettlementOutboxReactor.
	tid := uuid.NewV7()
	cid := uuid.NewV7()
	settledAt := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	v1Payload, err := json.Marshal(eventsv1.TransferSettled{
		TransferID:           tid,
		CustomerID:           cid,
		SourceAccountID:      "src-legacy",
		DestinationAccountID: "dst-legacy",
		AmountMinor:          50000,
		Currency:             "USD",
		ProviderReference:    "legacy-prov-ref",
		SettledAt:            settledAt,
	})
	if err != nil {
		t.Fatalf("marshal v1 event: %v", err)
	}
	evID := uuid.NewV7()
	if _, err := app.Pool.Exec(ctx, `
		INSERT INTO transfers.stream_heads (stream_type, stream_id, stream_version, updated_at)
		VALUES ($1, $2, 1, $3)
	`, transferpersist.StreamTypeTransfer, tid.String(), settledAt); err != nil {
		t.Fatalf("insert legacy stream_head: %v", err)
	}
	if _, err := app.Pool.Exec(ctx, `
		INSERT INTO transfers.events (event_id, stream_type, stream_id, stream_version, event_type, event_version, payload, metadata, created_at)
		VALUES ($1, $2, $3, 1, 'TransferSettled', 1, $4, '{}'::jsonb, $5)
	`, evID.String(), transferpersist.StreamTypeTransfer, tid.String(), v1Payload, settledAt); err != nil {
		t.Fatalf("insert legacy v1 event: %v", err)
	}

	tStore := transferpersist.NewEventStore()
	upcastTx, err := app.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin upcast tx: %v", err)
	}
	stream, err := tStore.ReadStream(ctx, upcastTx, transferpersist.StreamTypeTransfer, tid.String(), nil, nil)
	if err != nil {
		_ = upcastTx.Rollback(ctx)
		t.Fatalf("read legacy v1 stream: %v", err)
	}
	decoded, err := app.Crypto.RedactedCodec.Decode(ctx, struct{}{}, stream.Events[0])
	if err != nil {
		_ = upcastTx.Rollback(ctx)
		t.Fatalf("decode & upcast DB-backed historical v1 TransferSettled: %v", err)
	}
	upcasted, ok := decoded.(eventsv2.TransferSettled)
	if !ok {
		_ = upcastTx.Rollback(ctx)
		t.Fatalf("expected eventsv2.TransferSettled after upcast, got %T", decoded)
	}
	if upcasted.SettlementRail != "WIRE" || upcasted.SettlementBatchID != "legacy-v1" || upcasted.ProviderReference != "legacy-prov-ref" {
		_ = upcastTx.Rollback(ctx)
		t.Fatalf("unexpected upcasted v2 event: %+v", upcasted)
	}
	reactor := transferreact.NewSettlementOutboxReactor(app.Crypto.RedactedCodec, watermill.NopLogger{})
	if err := reactor.React(ctx, upcastTx, stream.Events[0]); err != nil {
		_ = upcastTx.Rollback(ctx)
		t.Fatalf("SettlementOutboxReactor.React on legacy v1 row: %v", err)
	}
	if err := upcastTx.Commit(ctx); err != nil {
		t.Fatalf("commit upcast outbox tx: %v", err)
	}
	var legacyOutboxCount int
	if err := app.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.outbox_messages`).Scan(&legacyOutboxCount); err != nil || legacyOutboxCount != 3 {
		t.Fatalf("expected 3 atomic outbox messages for legacy v1 row, got %d err=%v", legacyOutboxCount, err)
	}

	// 2. Standard settlement (999_999, just below 1_000_000) via v2 subscriber:
	//    posts standard ledger entry, does NOT create compliance review.
	v2Sub := ledgersub.NewTransferSettledV2Subscriber(app.CmdBus)
	stdTID := uuid.NewV7()
	stdPB, _ := proto.Marshal(&transfersv2.TransferSettledV2{
		TransferId:            stdTID.String(),
		CustomerId:            cid.String(),
		SourceAccountId:       "src-std",
		DestinationAccountId:  "dst-std",
		AmountMinor:           999_999,
		Currency:              "USD",
		ExternalSettlementRef: "ext-std-ref",
		SettlementRail:        "ACH",
		SettlementBatchId:     "batch-std-1",
		SettledAt:             timestamppb.New(settledAt),
	})
	if err := v2Sub(message.NewMessage(uuid.NewV7().String(), stdPB)); err != nil {
		t.Fatalf("v2 standard settlement subscriber: %v", err)
	}
	stdBal, err := query.Execute[[]ledgerqv1.AccountBalance](ctx, app.QueryBus, ledgerqv1.GetAccountBalances{AccountID: "dst-std"})
	if err != nil || len(stdBal) != 1 || stdBal[0].NetBalanceMinor != 999_999 {
		t.Fatalf("expected standard settlement balance 999999, got %+v err=%v", stdBal, err)
	}

	// 3. High-value settlement (1_000_000, exact inclusive threshold) via v2 subscriber:
	//    posts standard ledger entry AND requests compliance review!
	hvTID := uuid.NewV7()
	hvEntryID := ledgerdomain.EntryIDForTransfer(hvTID).String()
	hvPB, _ := proto.Marshal(&transfersv2.TransferSettledV2{
		TransferId:            hvTID.String(),
		CustomerId:            cid.String(),
		SourceAccountId:       "src-hv",
		DestinationAccountId:  "dst-hv",
		AmountMinor:           1_000_000,
		Currency:              "EUR",
		ExternalSettlementRef: "ext-hv-ref",
		SettlementRail:        "SEPA",
		SettlementBatchId:     "batch-hv-42",
		SettledAt:             timestamppb.New(settledAt),
	})
	if err := v2Sub(message.NewMessage(uuid.NewV7().String(), hvPB)); err != nil {
		t.Fatalf("v2 high-value settlement subscriber: %v", err)
	}
	hvBal, err := query.Execute[[]ledgerqv1.AccountBalance](ctx, app.QueryBus, ledgerqv1.GetAccountBalances{AccountID: "dst-hv"})
	if err != nil || len(hvBal) != 1 || hvBal[0].NetBalanceMinor != 1_000_000 {
		t.Fatalf("expected high-value settlement balance 1000000, got %+v err=%v", hvBal, err)
	}

	// Project compliance_reviews from real ledger.events.
	lStore := ledgerpersist.NewEventStore()
	compProj := ledgerproj.NewComplianceReviewsProjection()
	projectEntry := func(entryID string) {
		tx, err := app.Pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin tx: %v", err)
		}
		st, err := lStore.ReadStream(ctx, tx, ledgerpersist.StreamTypeJournalEntry, entryID, nil, nil)
		if err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("read ledger stream: %v", err)
		}
		for _, e := range st.Events {
			if err := compProj.Handle(ctx, tx, e); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("compliance projection handle: %v", err)
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit compliance projection tx: %v", err)
		}
	}
	projectEntry(ledgerdomain.EntryIDForTransfer(stdTID).String())
	projectEntry(hvEntryID)

	reviews, err := query.Execute[[]ledgerqv1.ComplianceReviewSummary](ctx, app.QueryBus, ledgerqv1.ListComplianceReviews{})
	if err != nil || len(reviews) != 1 || reviews[0].EntryID != hvEntryID || reviews[0].Status != "pending" || reviews[0].SettlementRail != "SEPA" || reviews[0].SettlementBatchID != "batch-hv-42" {
		t.Fatalf("expected exactly 1 pending high-value compliance review, got %+v err=%v", reviews, err)
	}

	// 4. Verify RBAC + completion lifecycle over HTTP.
	srv, err := httpdelivery.NewHTTPHandler(app.CmdBus, app.QueryBus, newTestTokens(), testWebhookSec, nil)
	if err != nil {
		t.Fatalf("build http handler: %v", err)
	}

	// Compliance officer can read ledger account balances (200).
	balReq := httptest.NewRequest(http.MethodGet, "/api/v1/ledger/accounts/dst-hv/balances", nil)
	balReq.Header.Set("Authorization", "Bearer "+testComplianceTok)
	balRW := httptest.NewRecorder()
	srv.ServeHTTP(balRW, balReq)
	if balRW.Code != http.StatusOK {
		t.Fatalf("expected 200 for compliance officer reading account balances, got %d: %s", balRW.Code, balRW.Body.String())
	}

	// Operator cannot complete compliance review (403).
	forbidReq := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/entries/"+hvEntryID+"/compliance-review/complete", strings.NewReader(`{"decision":"approved"}`))
	forbidReq.Header.Set("Authorization", "Bearer "+testOperatorTok)
	forbidReq.Header.Set("Content-Type", "application/json")
	forbidRW := httptest.NewRecorder()
	srv.ServeHTTP(forbidRW, forbidReq)
	if forbidRW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator completing compliance review, got %d", forbidRW.Code)
	}

	// Compliance officer approves (200).
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/entries/"+hvEntryID+"/compliance-review/complete", strings.NewReader(`{"decision":"approved","notes":"ok"}`))
	okReq.Header.Set("Authorization", "Bearer "+testComplianceTok)
	okReq.Header.Set("Content-Type", "application/json")
	okRW := httptest.NewRecorder()
	srv.ServeHTTP(okRW, okReq)
	if okRW.Code != http.StatusOK {
		t.Fatalf("expected 200 for compliance officer approving review, got %d: %s", okRW.Code, okRW.Body.String())
	}

	// Conflicting decision returns 409.
	confReq := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/entries/"+hvEntryID+"/compliance-review/complete", strings.NewReader(`{"decision":"flagged","notes":"late"}`))
	confReq.Header.Set("Authorization", "Bearer "+testComplianceTok)
	confReq.Header.Set("Content-Type", "application/json")
	confRW := httptest.NewRecorder()
	srv.ServeHTTP(confRW, confReq)
	if confRW.Code != http.StatusConflict {
		t.Fatalf("expected 409 for conflicting compliance decision, got %d", confRW.Code)
	}
}
