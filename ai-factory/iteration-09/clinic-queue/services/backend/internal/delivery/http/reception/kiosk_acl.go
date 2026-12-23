package reception

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"eventsalsa.dev/cqrs/query"

	publicerrors "clinicqueue.dev/backend/internal/component/reception/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

// NewKioskACLMiddleware authenticates kiosk check-in requests at the HTTP edge
// and attaches the verified credential for the handler.
func NewKioskACLMiddleware(queries *query.Bus, kioskKey []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/kiosk/check-ins" {
				next.ServeHTTP(w, r)
				return
			}
			credentialID := strings.TrimSpace(r.Header.Get("X-Kiosk-Credential-Id"))
			secret := r.Header.Get("X-Kiosk-Secret")
			if credentialID == "" || secret == "" {
				writeKioskError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			view, err := query.Execute[publicqueries.KioskCredentialView](r.Context(), queries, publicqueries.GetKioskCredential{CredentialID: credentialID})
			if err != nil {
				if errors.Is(err, publicerrors.ErrKioskCredentialNotFound) {
					writeKioskError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
					return
				}
				writeKioskError(w, http.StatusInternalServerError, "internal_error", "internal error")
				return
			}
			if !shared.VerifyKioskSecret(kioskKey, secret, view.SecretHash) {
				writeKioskError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
				return
			}
			ctx := shared.WithKioskCredential(r.Context(), shared.KioskCredential{
				CredentialID: view.CredentialID,
				LocationID:   view.LocationID,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeKioskError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ogen.ErrorResponse{Code: code, Message: message})
}
