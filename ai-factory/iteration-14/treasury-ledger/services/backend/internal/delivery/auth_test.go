package delivery_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"eventsalsa.dev/cqrs/command"

	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

func TestOperationRolesCoverAllGeneratedOperations(t *testing.T) {
	allOps := []openapi.OperationName{
		openapi.ApproveTransferOperation,
		openapi.CancelTransferOperation,
		openapi.CloseAccountOperation,
		openapi.EraseTransferBankDetailsOperation,
		openapi.GetAccountOperation,
		openapi.GetLedgerEntryOperation,
		openapi.GetTransferOperation,
		openapi.InitiateTransferOperation,
		openapi.ListAccountsOperation,
		openapi.ListLedgerEntriesOperation,
		openapi.ListTransfersOperation,
		openapi.OpenAccountOperation,
		openapi.PostJournalEntryOperation,
		openapi.RejectTransferOperation,
		openapi.ReverseTransferOperation,
	}
	for _, op := range allOps {
		roles, ok := delivery.OperationRoles[op]
		if !ok || len(roles) == 0 {
			t.Fatalf("operation %q missing from OperationRoles", op)
		}
	}
	if len(delivery.OperationRoles) != len(allOps) {
		t.Fatalf("OperationRoles count mismatch: got %d want %d", len(delivery.OperationRoles), len(allOps))
	}
}

func signToken(t *testing.T, priv ed25519.PrivateKey, sub string, roles []string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":   sub,
		"roles": roles,
		"exp":   time.Now().Add(time.Hour).Unix(),
		"iat":   time.Now().Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	s, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return s
}

func TestJWTSecurityHandler(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	sec, err := delivery.NewJWTSecurityHandler(pub)
	if err != nil {
		t.Fatalf("new security handler: %v", err)
	}

	// Missing token -> unauthorized (401).
	if _, err := sec.HandleBearerAuth(context.Background(), openapi.InitiateTransferOperation, openapi.BearerAuth{}); err == nil {
		t.Fatalf("expected error for empty token")
	}

	// Viewer calling InitiateTransfer -> forbidden (403).
	viewerTok := signToken(t, priv, "viewer-1", []string{delivery.RoleTreasuryViewer})
	_, err = sec.HandleBearerAuth(context.Background(), openapi.InitiateTransferOperation, openapi.BearerAuth{Token: viewerTok})
	rec := httptest.NewRecorder()
	delivery.OpaqueErrorHandler(context.Background(), rec, nil, err)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer initiateTransfer, got %d", rec.Code)
	}

	// Invalid signature -> unauthorized (401).
	_, wrongPriv, _ := ed25519.GenerateKey(rand.Reader)
	badTok := signToken(t, wrongPriv, "op-1", []string{delivery.RoleTreasuryOperator})
	_, err = sec.HandleBearerAuth(context.Background(), openapi.InitiateTransferOperation, openapi.BearerAuth{Token: badTok})
	rec = httptest.NewRecorder()
	delivery.OpaqueErrorHandler(context.Background(), rec, nil, err)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad signature, got %d", rec.Code)
	}

	// Compliance officer calling EraseTransferBankDetails -> allowed.
	compTok := signToken(t, priv, "comp-1", []string{delivery.RoleComplianceOfficer})
	ctx, err := sec.HandleBearerAuth(context.Background(), openapi.EraseTransferBankDetailsOperation, openapi.BearerAuth{Token: compTok})
	if err != nil {
		t.Fatalf("expected allowed, got %v", err)
	}
	actor, ok := delivery.ActorFromContext(ctx)
	if !ok || actor.Subject != "comp-1" {
		t.Fatalf("unexpected actor: %+v ok=%v", actor, ok)
	}

	// Approver can approve/reject/reverse but cannot initiate transfer.
	approverTok := signToken(t, priv, "approver-1", []string{delivery.RoleTreasuryApprover})
	for _, allowed := range []openapi.OperationName{
		openapi.ApproveTransferOperation,
		openapi.RejectTransferOperation,
		openapi.ReverseTransferOperation,
		openapi.ListTransfersOperation,
		openapi.GetTransferOperation,
		openapi.ListAccountsOperation,
		openapi.GetAccountOperation,
		openapi.ListLedgerEntriesOperation,
		openapi.GetLedgerEntryOperation,
	} {
		if _, err := sec.HandleBearerAuth(context.Background(), allowed, openapi.BearerAuth{Token: approverTok}); err != nil {
			t.Fatalf("expected approver allowed on %s, got %v", allowed, err)
		}
	}
	if _, err := sec.HandleBearerAuth(context.Background(), openapi.InitiateTransferOperation, openapi.BearerAuth{Token: approverTok}); err == nil {
		t.Fatalf("expected approver denied on initiateTransfer")
	}

	// Operator denied on approve/reject/reverse.
	opTok := signToken(t, priv, "op-1", []string{delivery.RoleTreasuryOperator})
	for _, denied := range []openapi.OperationName{
		openapi.ApproveTransferOperation,
		openapi.RejectTransferOperation,
		openapi.ReverseTransferOperation,
	} {
		if _, err := sec.HandleBearerAuth(context.Background(), denied, openapi.BearerAuth{Token: opTok}); err == nil {
			t.Fatalf("expected operator denied on %s", denied)
		}
	}

	// Finance viewer can read ledger accounts/entries only; denied on transfers & mutations.
	finTok := signToken(t, priv, "fin-1", []string{delivery.RoleFinanceViewer})
	for _, allowed := range []openapi.OperationName{
		openapi.ListAccountsOperation,
		openapi.GetAccountOperation,
		openapi.ListLedgerEntriesOperation,
		openapi.GetLedgerEntryOperation,
	} {
		if _, err := sec.HandleBearerAuth(context.Background(), allowed, openapi.BearerAuth{Token: finTok}); err != nil {
			t.Fatalf("expected finance_viewer allowed on %s, got %v", allowed, err)
		}
	}
	for _, denied := range []openapi.OperationName{
		openapi.ListTransfersOperation,
		openapi.GetTransferOperation,
		openapi.InitiateTransferOperation,
		openapi.OpenAccountOperation,
		openapi.PostJournalEntryOperation,
		openapi.ApproveTransferOperation,
		openapi.ReverseTransferOperation,
	} {
		if _, err := sec.HandleBearerAuth(context.Background(), denied, openapi.BearerAuth{Token: finTok}); err == nil {
			t.Fatalf("expected finance_viewer denied on %s", denied)
		}
	}
}

type fnCmdHandler[C any] func(context.Context, C) error

func (f fnCmdHandler[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

func TestSettlementWebhookSecurity(t *testing.T) {
	dispatched := 0
	bus, err := command.NewBus()
	if err != nil {
		t.Fatalf("new bus: %v", err)
	}
	if err := command.Register(bus, fnCmdHandler[*cmdsv1.RecordSettlementCallback](func(_ context.Context, _ *cmdsv1.RecordSettlementCallback) error {
		dispatched++
		return nil
	})); err != nil {
		t.Fatalf("register handler: %v", err)
	}

	secret := "test-webhook-secret"
	wh, err := delivery.NewSettlementWebhookHandler(secret, bus, nil)
	if err != nil {
		t.Fatalf("new webhook: %v", err)
	}

	body := []byte(`{"transfer_id":"11111111-1111-4111-8111-111111111111","outcome":"settled","amount_minor":500,"currency":"USD","provider_ref":"ref-1"}`)
	sign := func(ts string, b []byte) string {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write([]byte(ts))
		_, _ = mac.Write([]byte{'.'})
		_, _ = mac.Write(b)
		return "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}

	// Missing signature -> 401.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, delivery.WebhookPath, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("missing sig: code=%d dispatched=%d", rec.Code, dispatched)
	}

	// Stale timestamp (>5m) -> 401.
	staleTS := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, delivery.WebhookPath, bytes.NewReader(body))
	req.Header.Set("X-Signature-Timestamp", staleTS)
	req.Header.Set("X-Signature", sign(staleTS, body))
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("stale sig: code=%d dispatched=%d", rec.Code, dispatched)
	}

	// Tampered body -> 401.
	nowTS := strconv.FormatInt(time.Now().Unix(), 10)
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, delivery.WebhookPath, bytes.NewReader([]byte(`{"tampered":true}`)))
	req.Header.Set("X-Signature-Timestamp", nowTS)
	req.Header.Set("X-Signature", sign(nowTS, body))
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("tampered sig: code=%d dispatched=%d", rec.Code, dispatched)
	}

	// Valid signature -> 202 and dispatched once.
	req = httptest.NewRequestWithContext(context.Background(), http.MethodPost, delivery.WebhookPath, bytes.NewReader(body))
	req.Header.Set("X-Signature-Timestamp", nowTS)
	req.Header.Set("X-Signature", sign(nowTS, body))
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || dispatched != 1 {
		t.Fatalf("valid sig: code=%d dispatched=%d body=%s", rec.Code, dispatched, rec.Body.String())
	}
}
