//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestHTTPAuthUnauthorizedForbidden(t *testing.T) {
	patientID := newID("auth-patient")
	registerPatientOK(t, patientID, "Auth Patient", "+1555222001")

	t.Run("missing token returns 401", func(t *testing.T) {
		res := rawAPI(t, testServer.URL, http.MethodPost, "/v1/patients", "", "", registerBody(newID("auth"), "No Token", "+1"))
		requireErrorBody(t, res, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("malformed token returns 401", func(t *testing.T) {
		res := rawAPI(t, testServer.URL, http.MethodPost, "/v1/patients", "Bearer not-a-token", "", registerBody(newID("auth"), "Bad Token", "+1"))
		requireErrorBody(t, res, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("wrong signature returns 401", func(t *testing.T) {
		token, err := rest.SignToken([]byte("other-secret"), rest.TokenClaims{
			Subject:   "user",
			Role:      rest.RoleReceptionist,
			ExpiresAt: time.Now().Add(time.Hour).Unix(),
		})
		if err != nil {
			t.Fatalf("sign wrong-secret token: %v", err)
		}
		res := rawAPI(t, testServer.URL, http.MethodPost, "/v1/patients", "Bearer "+token, "", registerBody(newID("auth"), "Wrong Secret", "+1"))
		requireErrorBody(t, res, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		token, err := rest.SignToken(testConfig.AuthHMACSecret, rest.TokenClaims{
			Subject:   "user",
			Role:      rest.RoleReceptionist,
			ExpiresAt: time.Now().Add(-time.Minute).Unix(),
		})
		if err != nil {
			t.Fatalf("sign expired token: %v", err)
		}
		res := rawAPI(t, testServer.URL, http.MethodPost, "/v1/patients", "Bearer "+token, "", registerBody(newID("auth"), "Expired", "+1"))
		requireErrorBody(t, res, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("wrong role returns 403", func(t *testing.T) {
		receptionist := "Bearer " + bearerToken(t, rest.RoleReceptionist)
		clinician := "Bearer " + bearerToken(t, rest.RoleClinician)
		privacyOfficer := "Bearer " + bearerToken(t, rest.RolePrivacyOfficer)

		requireErrorBody(t, rawAPI(t, testServer.URL, http.MethodDelete, "/v1/patients/"+patientID, receptionist, "", `{}`), http.StatusForbidden, "forbidden")
		requireErrorBody(t, rawAPI(t, testServer.URL, http.MethodPost, "/v1/patients", clinician, "", registerBody(newID("auth"), "Wrong Role", "+1")), http.StatusForbidden, "forbidden")
		requireErrorBody(t, rawAPI(t, testServer.URL, http.MethodGet, "/v1/patients/"+patientID, privacyOfficer, "", ""), http.StatusForbidden, "forbidden")
		requireErrorBody(t, rawAPI(t, testServer.URL, http.MethodPost, "/v1/consultations/x/start", receptionist, "", `{}`), http.StatusForbidden, "forbidden")
		requireErrorBody(t, rawAPI(t, testServer.URL, http.MethodPost, "/v1/kiosk-tokens", clinician, "", `{"kiosk_id":"x"}`), http.StatusForbidden, "forbidden")
	})
}
