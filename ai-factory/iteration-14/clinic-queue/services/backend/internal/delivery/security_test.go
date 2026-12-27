package delivery_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/example/clinic-queue/services/backend/internal/delivery"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func signToken(t *testing.T, key []byte, sub, role, iss, aud string, exp time.Time) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  sub,
		"role": role,
		"iss":  iss,
		"aud":  aud,
		"exp":  exp.Unix(),
	})
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return s
}

func TestOperationRolesCoversAllGeneratedOperations(t *testing.T) {
	t.Parallel()
	allOps := []oas.OperationName{
		oas.CallNextPatientOperation,
		oas.CancelQueueEntryOperation,
		oas.CheckInPatientOperation,
		oas.CompleteConsultationOperation,
		oas.ErasePatientDataOperation,
		oas.EscalateQueueEntryPriorityOperation,
		oas.GetConsultationSummaryOperation,
		oas.GetPatientSummaryOperation,
		oas.IssueKioskCredentialOperation,
		oas.ListConsultationNotesOperation,
		oas.ListConsultationSummariesOperation,
		oas.ListKioskCredentialsOperation,
		oas.ListPatientSummariesOperation,
		oas.ListQueueBoardOperation,
		oas.MarkQueueEntryNoShowOperation,
		oas.RecordConsultationNoteOperation,
		oas.RecordConsultationOutcomeOperation,
		oas.RegisterPatientOperation,
		oas.StartConsultationOperation,
		oas.VerifyKioskCredentialOperation,
	}
	for _, op := range allOps {
		roles, ok := delivery.OperationRoles[op]
		if !ok || len(roles) == 0 {
			t.Errorf("operation %q missing from OperationRoles", op)
		}
	}
	if len(delivery.OperationRoles) != len(allOps) {
		t.Errorf("OperationRoles has %d entries, expected %d", len(delivery.OperationRoles), len(allOps))
	}
}

func TestSecurityHandler401Vs403(t *testing.T) {
	t.Parallel()
	key := []byte("01234567890123456789012345678901")
	sec, err := delivery.NewSecurityHandler(key, "clinic-queue", "clinic-queue-api")
	if err != nil {
		t.Fatalf("NewSecurityHandler: %v", err)
	}

	// Missing token -> 401
	_, err = sec.HandleBearerAuth(context.Background(), oas.RegisterPatientOperation, oas.BearerAuth{})
	if !errors.Is(err, delivery.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}

	// Expired token -> 401
	expired := signToken(t, key, "u1", string(auth.RoleReceptionist), "clinic-queue", "clinic-queue-api", time.Now().Add(-time.Minute))
	_, err = sec.HandleBearerAuth(context.Background(), oas.RegisterPatientOperation, oas.BearerAuth{Token: expired})
	if !errors.Is(err, delivery.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated for expired token, got %v", err)
	}

	// Valid token, wrong role -> 403
	kioskTok := signToken(t, key, "kiosk-1", string(auth.RoleKiosk), "clinic-queue", "clinic-queue-api", time.Now().Add(time.Hour))
	_, err = sec.HandleBearerAuth(context.Background(), oas.ErasePatientDataOperation, oas.BearerAuth{Token: kioskTok})
	if !errors.Is(err, delivery.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	// Valid token, right role -> principal attached
	poTok := signToken(t, key, "po-1", string(auth.RolePrivacyOfficer), "clinic-queue", "clinic-queue-api", time.Now().Add(time.Hour))
	ctx, err := sec.HandleBearerAuth(context.Background(), oas.ErasePatientDataOperation, oas.BearerAuth{Token: poTok})
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	p, ok := auth.PrincipalFromContext(ctx)
	if !ok || p.Subject != "po-1" || p.Role != auth.RolePrivacyOfficer {
		t.Fatalf("unexpected principal: %+v (ok=%v)", p, ok)
	}
}

func TestErrorHandlerOpaqueResponses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"unauth", delivery.ErrUnauthenticated, http.StatusUnauthorized},
		{"forbidden", delivery.ErrForbidden, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rr := httptest.NewRecorder()
			delivery.ErrorHandler(context.Background(), rr, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil), tc.err)
			if rr.Code != tc.want {
				t.Fatalf("status = %d, want %d", rr.Code, tc.want)
			}
			body := strings.ToLower(rr.Body.String())
			if strings.Contains(body, "sqlstate") || strings.Contains(body, "panic") || strings.Contains(body, "goroutine") {
				t.Fatalf("error body leaked internal detail: %q", body)
			}
		})
	}
}
