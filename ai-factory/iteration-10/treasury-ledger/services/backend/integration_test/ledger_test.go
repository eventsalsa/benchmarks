//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	ledgerdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

func TestLedger_BalancedPostingReversalAndRBAC(t *testing.T) {
	app := newTestApp(t)
	ctx := context.Background()

	tid := uuid.NewV7()
	eid := ledgerdomain.EntryIDForTransfer(tid).String()

	// 1. Post settlement entry.
	postCmd := cmdv1.PostSettlementEntry{
		EntryID:              eid,
		TransferID:           tid.String(),
		SourceAccountID:      "acct-src-usd",
		DestinationAccountID: "acct-dst-usd",
		AmountMinor:          50000,
		Currency:             "USD",
		ProviderReference:    "prov-xyz",
		PostedAt:             time.Now().UTC(),
	}
	if err := app.CmdBus.Dispatch(ctx, postCmd); err != nil {
		t.Fatalf("post settlement entry: %v", err)
	}

	// 2. Duplicate delivery is idempotent no-op.
	if err := app.CmdBus.Dispatch(ctx, postCmd); err != nil {
		t.Fatalf("duplicate post settlement entry: %v", err)
	}

	srcBal, err := query.Execute[[]qv1.AccountBalance](ctx, app.QueryBus, qv1.GetAccountBalances{AccountID: "acct-src-usd"})
	if err != nil || len(srcBal) != 1 || srcBal[0].TotalDebitedMinor != 50000 || srcBal[0].NetBalanceMinor != -50000 {
		t.Fatalf("unexpected source balance after post: %+v err=%v", srcBal, err)
	}
	dstBal, err := query.Execute[[]qv1.AccountBalance](ctx, app.QueryBus, qv1.GetAccountBalances{AccountID: "acct-dst-usd"})
	if err != nil || len(dstBal) != 1 || dstBal[0].TotalCreditedMinor != 50000 || dstBal[0].NetBalanceMinor != 50000 {
		t.Fatalf("unexpected dest balance after post: %+v err=%v", dstBal, err)
	}

	// 3. Reverse entry -> balanced compensating posting brings net balances back to 0.
	if err := app.CmdBus.Dispatch(ctx, cmdv1.ReverseJournalEntry{
		EntryID:    eid,
		Reason:     "settlement dispute",
		ReversedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("reverse journal entry: %v", err)
	}
	srcBal, _ = query.Execute[[]qv1.AccountBalance](ctx, app.QueryBus, qv1.GetAccountBalances{AccountID: "acct-src-usd"})
	dstBal, _ = query.Execute[[]qv1.AccountBalance](ctx, app.QueryBus, qv1.GetAccountBalances{AccountID: "acct-dst-usd"})
	if srcBal[0].NetBalanceMinor != 0 || dstBal[0].NetBalanceMinor != 0 {
		t.Fatalf("expected net balance 0 after reversal, got src=%d dst=%d", srcBal[0].NetBalanceMinor, dstBal[0].NetBalanceMinor)
	}

	// 4. Verify HTTP RBAC: 401 unauthenticated, 403 operator trying to reverse.
	srv, err := httpdelivery.NewHTTPHandler(app.CmdBus, app.QueryBus, newTestTokens(), testWebhookSec, nil)
	if err != nil {
		t.Fatalf("build http handler: %v", err)
	}

	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/entries/"+eid+"/reverse", strings.NewReader(`{"reason":"x"}`))
	unauthReq.Header.Set("Content-Type", "application/json")
	unauthRW := httptest.NewRecorder()
	srv.ServeHTTP(unauthRW, unauthReq)
	if unauthRW.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthRW.Code)
	}

	forbidReq := httptest.NewRequest(http.MethodPost, "/api/v1/ledger/entries/"+eid+"/reverse", strings.NewReader(`{"reason":"x"}`))
	forbidReq.Header.Set("Content-Type", "application/json")
	forbidReq.Header.Set("Authorization", "Bearer "+testOperatorTok)
	forbidRW := httptest.NewRecorder()
	srv.ServeHTTP(forbidRW, forbidReq)
	if forbidRW.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator calling reverse, got %d", forbidRW.Code)
	}
}
