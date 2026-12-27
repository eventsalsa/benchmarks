package delivery_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

func signHS256(t *testing.T, secret []byte, sub, role string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  sub,
		"role": role,
		"exp":  exp.Unix(),
	})
	s, err := tok.SignedString(secret)
	if err != nil {
		t.Fatalf("sign hs256: %v", err)
	}
	return s
}

func TestOperationAllowedRolesCoversAllProtectedOps(t *testing.T) {
	allProtected := []gen.OperationName{
		gen.CreateTransferOperation,
		gen.ApproveTransferOperation,
		gen.RejectTransferOperation,
		gen.ReverseTransferOperation,
		gen.CancelTransferOperation,
		gen.GetTransferOperation,
		gen.ListTransfersOperation,
		gen.OpenAccountOperation,
		gen.FreezeAccountOperation,
		gen.CloseAccountOperation,
		gen.GetAccountOperation,
		gen.ListAccountsOperation,
		gen.GetAccountBalanceOperation,
		gen.ListLedgerEntriesOperation,
	}
	for _, op := range allProtected {
		roles, ok := delivery.OperationAllowedRoles[op]
		if !ok || len(roles) == 0 {
			t.Fatalf("operation %q missing from OperationAllowedRoles", op)
		}
	}
	if len(delivery.OperationAllowedRoles) != len(allProtected) {
		t.Fatalf("OperationAllowedRoles has %d entries, want %d", len(delivery.OperationAllowedRoles), len(allProtected))
	}

	// Verify exact 3-role RBAC matrix.
	secret := []byte("0123456789abcdef0123456789abcdef")
	sec, err := delivery.NewSecurityHandler(delivery.JWTConfig{HS256Secret: secret})
	if err != nil {
		t.Fatalf("new security handler: %v", err)
	}
	exp := time.Now().Add(time.Hour)
	matrix := []struct {
		op       gen.OperationName
		operator bool
		approver bool
		viewer   bool
	}{
		{gen.CreateTransferOperation, true, false, false},
		{gen.CancelTransferOperation, true, false, false},
		{gen.OpenAccountOperation, true, false, false},
		{gen.FreezeAccountOperation, true, false, false},
		{gen.CloseAccountOperation, true, false, false},
		{gen.ApproveTransferOperation, false, true, false},
		{gen.RejectTransferOperation, false, true, false},
		{gen.ReverseTransferOperation, false, true, false},
		{gen.GetTransferOperation, true, true, true},
		{gen.ListTransfersOperation, true, true, true},
		{gen.GetAccountOperation, true, true, true},
		{gen.ListAccountsOperation, true, true, true},
		{gen.GetAccountBalanceOperation, true, true, true},
		{gen.ListLedgerEntriesOperation, true, true, true},
	}
	for _, tc := range matrix {
		for _, roleCheck := range []struct {
			role string
			want bool
		}{
			{delivery.RoleTreasuryOperator, tc.operator},
			{delivery.RoleTreasuryApprover, tc.approver},
			{delivery.RoleFinanceViewer, tc.viewer},
		} {
			tok := signHS256(t, secret, "u-"+roleCheck.role, roleCheck.role, exp)
			_, authErr := sec.HandleBearerAuth(context.Background(), tc.op, gen.BearerAuth{Token: tok})
			if roleCheck.want && authErr != nil {
				t.Fatalf("op=%s role=%s: expected allow, got %v", tc.op, roleCheck.role, authErr)
			}
			if !roleCheck.want && authErr == nil {
				t.Fatalf("op=%s role=%s: expected forbidden, got nil", tc.op, roleCheck.role)
			}
		}
	}
}

func TestHTTPAuthReturnsDistinct401And403(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	sec, err := delivery.NewSecurityHandler(delivery.JWTConfig{HS256Secret: secret})
	if err != nil {
		t.Fatalf("new security handler: %v", err)
	}
	cmdBus, err := command.NewBus()
	if err != nil {
		t.Fatalf("new cmd bus: %v", err)
	}
	qBus, err := query.NewBus()
	if err != nil {
		t.Fatalf("new query bus: %v", err)
	}
	wh, err := delivery.NewWebhookHandler(secret, 5*time.Minute, cmdBus)
	if err != nil {
		t.Fatalf("new webhook handler: %v", err)
	}
	mux, err := delivery.NewHTTPHandler(delivery.NewHandler(cmdBus, qBus, nil), sec, wh)
	if err != nil {
		t.Fatalf("new http handler: %v", err)
	}

	// Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodGet, "/v1/transfers", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401 (body=%s)", rec.Code, rec.Body.String())
	}

	// Expired JWT -> 401
	expiredTok := signHS256(t, secret, "u1", delivery.RoleTreasuryOperator, time.Now().Add(-time.Minute))
	req = httptest.NewRequest(http.MethodGet, "/v1/transfers", nil)
	req.Header.Set("Authorization", "Bearer "+expiredTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired status = %d, want 401", rec.Code)
	}

	// finance_viewer calling write endpoint -> 403
	viewerTok := signHS256(t, secret, "viewer-1", delivery.RoleFinanceViewer, time.Now().Add(time.Hour))
	req = httptest.NewRequest(http.MethodPost, "/v1/accounts", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer "+viewerTok)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer write status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}

	// Public healthz & readyz -> 200 without auth
	for _, path := range []string{"/healthz", "/readyz"} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}

	// Non-POST on webhook endpoint -> opaque JSON 405 (not 404 plain text)
	req = httptest.NewRequest(http.MethodGet, "/v1/webhooks/payment-provider/settlement", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed || !strings.Contains(rec.Body.String(), `"method not allowed"`) {
		t.Fatalf("GET webhook: code=%d body=%q, want 405 JSON", rec.Code, rec.Body.String())
	}
}

func TestRS256Verification(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	sec, err := delivery.NewSecurityHandler(delivery.JWTConfig{RS256PubKey: &priv.PublicKey})
	if err != nil {
		t.Fatalf("new security handler: %v", err)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub":   "op-rsa",
		"roles": []string{delivery.RoleTreasuryOperator},
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign rs256: %v", err)
	}
	ctx, err := sec.HandleBearerAuth(context.Background(), gen.CreateTransferOperation, gen.BearerAuth{Token: signed})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := delivery.PrincipalFromContext(ctx)
	if !ok || p.Subject != "op-rsa" {
		t.Fatalf("unexpected principal: %+v (ok=%v)", p, ok)
	}
}

func TestWebhookHMACVerification(t *testing.T) {
	secret := []byte("webhook-secret-key-0123456789abcdef")
	cmdBus, err := command.NewBus()
	if err != nil {
		t.Fatalf("new cmd bus: %v", err)
	}
	dispatched := 0
	if err = command.Register(cmdBus, command.Func[*transferscommandsv1.SettleTransfer](func(_ context.Context, _ *transferscommandsv1.SettleTransfer) error {
		dispatched++
		return nil
	})); err != nil {
		t.Fatalf("register settle: %v", err)
	}

	wh, err := delivery.NewWebhookHandler(secret, 5*time.Minute, cmdBus)
	if err != nil {
		t.Fatalf("new webhook handler: %v", err)
	}
	fixedNow := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	wh.WithClock(func() time.Time { return fixedNow })

	// Invalid JSON body with missing signature -> MUST return 401 (before decoding!)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader([]byte(`{not-json`)))
	rec := httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("missing sig: code=%d dispatched=%d, want 401/0", rec.Code, dispatched)
	}

	body := []byte(`{"transfer_id":"11111111-1111-1111-1111-111111111111","status":"settled","amount_minor":500,"currency":"USD","provider_ref":"prov-1"}`)

	// Expired timestamp (> 5 min skew) -> 401
	oldTS := strconv.FormatInt(fixedNow.Add(-6*time.Minute).Unix(), 10)
	oldSig := hex.EncodeToString(delivery.ComputeWebhookMAC(secret, oldTS, body))
	req = httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader(body))
	req.Header.Set(delivery.HeaderSignatureTimestamp, oldTS)
	req.Header.Set(delivery.HeaderSignatureSHA256, oldSig)
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("expired sig: code=%d dispatched=%d, want 401/0", rec.Code, dispatched)
	}

	// Bad signature -> 401
	goodTS := strconv.FormatInt(fixedNow.Unix(), 10)
	req = httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader(body))
	req.Header.Set(delivery.HeaderSignatureTimestamp, goodTS)
	req.Header.Set(delivery.HeaderSignatureSHA256, fmt.Sprintf("%064x", 1))
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || dispatched != 0 {
		t.Fatalf("bad sig: code=%d dispatched=%d, want 401/0", rec.Code, dispatched)
	}

	// Valid signature -> 202 and dispatches SettleTransfer
	goodSig := hex.EncodeToString(delivery.ComputeWebhookMAC(secret, goodTS, body))
	req = httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader(body))
	req.Header.Set(delivery.HeaderSignatureTimestamp, goodTS)
	req.Header.Set(delivery.HeaderSignatureSHA256, goodSig)
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || dispatched != 1 {
		t.Fatalf("valid sig: code=%d dispatched=%d (body=%s), want 202/1", rec.Code, dispatched, rec.Body.String())
	}

	// FailTransfer on already finalized transfer returns exact 409 "transfer already finalized"
	if regErr := command.Register(cmdBus, command.Func[*transferscommandsv1.FailTransfer](func(_ context.Context, _ *transferscommandsv1.FailTransfer) error {
		return command.Reject(transferspublic.ErrTransferAlreadyFinalized)
	})); regErr != nil {
		t.Fatalf("register fail: %v", regErr)
	}
	failBody := []byte(`{"transfer_id":"11111111-1111-1111-1111-111111111111","status":"failed","reason":"late_err"}`)
	failSig := hex.EncodeToString(delivery.ComputeWebhookMAC(secret, goodTS, failBody))
	req = httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment-provider/settlement", bytes.NewReader(failBody))
	req.Header.Set(delivery.HeaderSignatureTimestamp, goodTS)
	req.Header.Set(delivery.HeaderSignatureSHA256, failSig)
	rec = httptest.NewRecorder()
	wh.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"transfer already finalized"`) {
		t.Fatalf("already finalized: code=%d body=%q, want 409 \"transfer already finalized\"", rec.Code, rec.Body.String())
	}
}
