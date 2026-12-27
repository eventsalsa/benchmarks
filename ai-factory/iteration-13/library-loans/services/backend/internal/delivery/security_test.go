package delivery_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/example/library-loans/services/backend/internal/delivery"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
)

func TestOperationRolesFullCoverage(t *testing.T) {
	allOps := []oas.OperationName{
		oas.AddBookOperation,
		oas.AddCopyOperation,
		oas.CheckoutCopyOperation,
		oas.ErasePatronOperation,
		oas.GetBookOperation,
		oas.GetCopyOperation,
		oas.GetFineOperation,
		oas.GetLoanOperation,
		oas.GetPatronOperation,
		oas.HealthzOperation,
		oas.ListBooksOperation,
		oas.ListCopiesOperation,
		oas.ListFinesOperation,
		oas.ListLoansOperation,
		oas.ListPatronsOperation,
		oas.ListReturnAuditLogsOperation,
		oas.PayFineOperation,
		oas.ReadyzOperation,
		oas.RegisterPatronOperation,
		oas.ReinstatePatronOperation,
		oas.ReleaseQuarantineOperation,
		oas.RetireCopyOperation,
		oas.ReturnCopyOperation,
		oas.SuspendPatronOperation,
		oas.UpdateBookOperation,
		oas.UpdatePatronContactOperation,
		oas.WaiveFineOperation,
	}
	for _, op := range allOps {
		if delivery.PublicOperations[op] {
			continue
		}
		roles, ok := delivery.OperationRoles[op]
		if !ok || len(roles) == 0 {
			t.Fatalf("operation %q missing from OperationRoles (fail-closed gap)", op)
		}
	}
}

func TestJWTSecurityHandlerAuthAndRBAC(t *testing.T) {
	secret := []byte("super-secret-signing-key-32bytes")
	sec := delivery.NewJWTSecurityHandler(secret, "library-loans", "library-loans-api")

	sign := func(sub string, roles []string, exp time.Time) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub":   sub,
			"roles": roles,
			"iss":   "library-loans",
			"aud":   "library-loans-api",
			"exp":   exp.Unix(),
		})
		s, err := tok.SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	ctx := context.Background()

	// Invalid / expired token -> ErrUnauthenticated
	if _, err := sec.HandleBearerAuth(ctx, oas.ListBooksOperation, oas.BearerAuth{Token: "bad"}); !errors.Is(err, delivery.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
	expired := sign("u-1", []string{auth.RoleLibrarian}, time.Now().Add(-5*time.Minute))
	if _, err := sec.HandleBearerAuth(ctx, oas.ListBooksOperation, oas.BearerAuth{Token: expired}); !errors.Is(err, delivery.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated for expired token, got %v", err)
	}

	// Patron cannot write or read audit logs or list patrons -> ErrForbidden
	patronTok := sign("p-1", []string{auth.RolePatron}, time.Now().Add(time.Hour))
	if _, err := sec.HandleBearerAuth(ctx, oas.RegisterPatronOperation, oas.BearerAuth{Token: patronTok}); !errors.Is(err, delivery.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for patron write, got %v", err)
	}
	if _, err := sec.HandleBearerAuth(ctx, oas.ListReturnAuditLogsOperation, oas.BearerAuth{Token: patronTok}); !errors.Is(err, delivery.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for patron audit read, got %v", err)
	}
	if _, err := sec.HandleBearerAuth(ctx, oas.ListPatronsOperation, oas.BearerAuth{Token: patronTok}); !errors.Is(err, delivery.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for patron list patrons, got %v", err)
	}

	// Auditor cannot read patron PII or write -> ErrForbidden
	auditorTok := sign("a-1", []string{auth.RoleAuditor}, time.Now().Add(time.Hour))
	if _, err := sec.HandleBearerAuth(ctx, oas.GetPatronOperation, oas.BearerAuth{Token: auditorTok}); !errors.Is(err, delivery.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for auditor patron PII, got %v", err)
	}
	if _, err := sec.HandleBearerAuth(ctx, oas.ListReturnAuditLogsOperation, oas.BearerAuth{Token: auditorTok}); err != nil {
		t.Fatalf("expected auditor audit read allowed, got %v", err)
	}

	// Librarian allowed everywhere
	libTok := sign("l-1", []string{auth.RoleLibrarian}, time.Now().Add(time.Hour))
	rctx, err := sec.HandleBearerAuth(ctx, oas.RegisterPatronOperation, oas.BearerAuth{Token: libTok})
	if err != nil {
		t.Fatalf("expected librarian allowed, got %v", err)
	}
	if c, ok := auth.ClaimsFromContext(rctx); !ok || c.Subject != "l-1" {
		t.Fatalf("expected claims in ctx, got %#v ok=%v", c, ok)
	}
}
