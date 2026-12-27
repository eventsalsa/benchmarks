package delivery_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/delivery"
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func TestAllOperationsHaveExplicitRBAC(t *testing.T) {
	allOps := []openapi.OperationName{
		openapi.RegisterPatientOperation,
		openapi.GetPatientOperation,
		openapi.ErasePatientOperation,
		openapi.IssueKioskCredentialOperation,
		openapi.ListKioskCredentialsOperation,
		openapi.VerifyKioskCredentialOperation,
		openapi.RevokeKioskCredentialOperation,
		openapi.CheckInPatientOperation,
		openapi.EscalateQueueEntryPriorityOperation,
		openapi.ListQueueBoardOperation,
		openapi.GetQueueEntryOperation,
		openapi.CallNextPatientOperation,
		openapi.CancelQueueEntryOperation,
		openapi.RecordNoShowOperation,
		openapi.GetPatientProfileOperation,
		openapi.ListConsultationsOperation,
		openapi.GetConsultationOperation,
		openapi.StartConsultationOperation,
		openapi.RecordConsultationNotesOperation,
		openapi.CompleteConsultationOperation,
	}
	if len(delivery.OperationRoles) != len(allOps) {
		t.Fatalf("OperationRoles count %d != allOps %d", len(delivery.OperationRoles), len(allOps))
	}
	for _, op := range allOps {
		roles, ok := delivery.OperationRoles[op]
		if !ok || len(roles) == 0 {
			t.Fatalf("operation %q missing explicit role allowlist", op)
		}
	}
}

func TestSecurityHandler_401And403DistinctAndOpaque(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal pubkey: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	verifier, err := auth.NewVerifier(pubPEM, "clinic-iss", "clinic-aud")
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	sh := delivery.NewSecurityHandler(verifier)

	sign := func(role string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
			"sub":  "user-1",
			"role": role,
			"iss":  "clinic-iss",
			"aud":  []string{"clinic-aud"},
			"exp":  time.Now().Add(time.Hour).Unix(),
		})
		s, signErr := tok.SignedString(priv)
		if signErr != nil {
			t.Fatalf("sign: %v", signErr)
		}
		return s
	}

	if _, err := sh.HandleBearerAuth(context.Background(), openapi.RegisterPatientOperation, openapi.BearerAuth{Token: "invalid"}); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected ErrUnauthenticated, got %v", err)
	}
	if _, err := sh.HandleBearerAuth(context.Background(), openapi.ErasePatientOperation, openapi.BearerAuth{Token: sign(auth.RoleReceptionist)}); !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for receptionist calling ErasePatient, got %v", err)
	}
	if _, err := sh.HandleBearerAuth(context.Background(), openapi.ErasePatientOperation, openapi.BearerAuth{Token: sign(auth.RolePrivacyOfficer)}); err != nil {
		t.Fatalf("expected privacy_officer allowed on ErasePatient, got %v", err)
	}

	cmdBus, _ := command.NewBus()
	qBus, _ := query.NewBus()
	mux, err := delivery.NewMux(cmdBus, qBus, verifier, func() bool { return true })
	if err != nil {
		t.Fatalf("new mux: %v", err)
	}

	// Unauthenticated -> 401
	req := httptest.NewRequest(http.MethodPost, "/v1/patients", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Wrong role -> 403
	req = httptest.NewRequest(http.MethodDelete, "/v1/patients/00000000-0000-0000-0000-000000000001", nil)
	req.Header.Set("Authorization", "Bearer "+sign(auth.RoleKiosk))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Health probes remain public
	for _, path := range []string{"/healthz", "/readyz"} {
		req = httptest.NewRequest(http.MethodGet, path, nil)
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on %s, got %d", path, rec.Code)
		}
	}
}
