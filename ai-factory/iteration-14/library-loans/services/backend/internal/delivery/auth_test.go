package delivery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func signTestJWT(t *testing.T, key []byte, sub, role string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  sub,
		"role": role,
		"exp":  time.Now().Add(time.Hour).Unix(),
	})
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return raw
}

func TestAuth_ExhaustiveOperationRoleMapAndSeparation(t *testing.T) {
	key := []byte("unit-test-signing-key-32-bytes!!")
	sec, err := NewJWTSecurityHandler(key)
	if err != nil {
		t.Fatalf("new security handler: %v", err)
	}

	// Verify all protected operations are declared explicitly.
	allProtected := []string{
		openapi.RegisterPatronOperation,
		openapi.ListPatronsOperation,
		openapi.GetPatronOperation,
		openapi.UpdatePatronContactOperation,
		openapi.SuspendPatronOperation,
		openapi.ReinstatePatronOperation,
		openapi.OverrideSuspensionOperation,
		openapi.ErasePatronDataOperation,
		openapi.RegisterCopyOperation,
		openapi.ListCopiesOperation,
		openapi.GetCopyOperation,
		openapi.ReleaseCopyFromQuarantineOperation,
		openapi.RetireCopyOperation,
		openapi.CheckoutCopyOperation,
		openapi.GetLoanOperation,
		openapi.ReturnCopyOperation,
		openapi.ListPatronLoansOperation,
		openapi.GetFineOperation,
		openapi.ListPatronFinesOperation,
		openapi.PayFineOperation,
		openapi.WaiveFineOperation,
		openapi.ListAuditRecordsOperation,
	}
	for _, op := range allProtected {
		if roles, ok := operationAllowedRoles[op]; !ok || len(roles) == 0 {
			t.Errorf("operation %q missing explicit role grant", op)
		}
	}

	// Unauthenticated (bad token) -> ErrUnauthenticated (401)
	if _, err := sec.HandleBearerAuth(context.Background(), openapi.ListPatronsOperation, openapi.BearerAuth{Token: "bad"}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}

	// Authenticated patron on librarian-only op -> ErrForbidden (403)
	patronTok := signTestJWT(t, key, "patron-1", RolePatron)
	if _, err := sec.HandleBearerAuth(context.Background(), openapi.RegisterPatronOperation, openapi.BearerAuth{Token: patronTok}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for patron on RegisterPatron, got %v", err)
	}

	// Authenticated librarian on manager-only ops -> ErrForbidden (403)
	libTok := signTestJWT(t, key, "lib-1", RoleLibrarian)
	for _, op := range []string{
		openapi.ReinstatePatronOperation,
		openapi.OverrideSuspensionOperation,
		openapi.WaiveFineOperation,
	} {
		if _, err := sec.HandleBearerAuth(context.Background(), op, openapi.BearerAuth{Token: libTok}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("expected ErrForbidden for librarian on %s, got %v", op, err)
		}
	}

	// Authenticated manager on ALL protected ops -> permitted
	mgrTok := signTestJWT(t, key, "mgr-1", RoleManager)
	for _, op := range allProtected {
		ctx, err := sec.HandleBearerAuth(context.Background(), op, openapi.BearerAuth{Token: mgrTok})
		if err != nil {
			t.Fatalf("expected manager to be authorized on %s, got %v", op, err)
		}
		p, ok := PrincipalFromContext(ctx)
		if !ok || p.Sub != "mgr-1" || p.Role != RoleManager {
			t.Fatalf("unexpected principal for manager on %s: %+v ok=%v", op, p, ok)
		}
	}

	// Unknown operation fails closed -> ErrForbidden (403)
	if _, err := sec.HandleBearerAuth(context.Background(), "UnknownOp", openapi.BearerAuth{Token: libTok}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unknown op, got %v", err)
	}

	// Verify uniform HTTP error responses map 401 vs 403 distinctly without leaking internals.
	srv, err := NewServer(NewHandler(Deps{}), key)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	req401 := httptest.NewRequest(http.MethodGet, "/v1/patrons", nil)
	rec401 := httptest.NewRecorder()
	srv.ServeHTTP(rec401, req401)
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d (%s)", rec401.Code, rec401.Body.String())
	}

	req403 := httptest.NewRequest(http.MethodGet, "/v1/audit-records", nil)
	req403.Header.Set("Authorization", "Bearer "+patronTok)
	rec403 := httptest.NewRecorder()
	srv.ServeHTTP(rec403, req403)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d (%s)", rec403.Code, rec403.Body.String())
	}

	reqLib403 := httptest.NewRequest(http.MethodPost, "/v1/patrons/11111111-1111-4111-8111-111111111111/override-suspension", nil)
	reqLib403.Header.Set("Authorization", "Bearer "+libTok)
	recLib403 := httptest.NewRecorder()
	srv.ServeHTTP(recLib403, reqLib403)
	if recLib403.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for librarian on override-suspension, got %d (%s)", recLib403.Code, recLib403.Body.String())
	}
}
