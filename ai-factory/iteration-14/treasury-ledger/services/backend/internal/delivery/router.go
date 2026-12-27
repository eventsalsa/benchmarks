package delivery

import (
	"encoding/json"
	"net/http"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

// NewMux mounts health probes, the HMAC-authenticated webhook, and the ogen OpenAPI server.
func NewMux(
	handler openapi.Handler,
	secHandler openapi.SecurityHandler,
	webhookHandler *SettlementWebhookHandler,
) (*http.ServeMux, error) {
	oasServer, err := openapi.NewServer(
		handler,
		secHandler,
		openapi.WithErrorHandler(OpaqueErrorHandler),
	)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", writeHealth("ok"))
	mux.HandleFunc("GET /readyz", writeHealth("ready"))
	mux.Handle("POST "+WebhookPath, webhookHandler)
	mux.Handle("/", oasServer)
	return mux, nil
}

func writeHealth(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": status})
	}
}
