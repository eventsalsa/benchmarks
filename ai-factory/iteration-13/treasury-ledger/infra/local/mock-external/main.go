package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
)

func main() {
	addr := os.Getenv("MOCK_ADDR")
	if addr == "" {
		addr = ":8090"
	}

	var (
		seq           atomic.Int64
		mu            sync.Mutex
		notifications []map[string]any
		payments      []map[string]any
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	mux.HandleFunc("POST /v1/payments", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		ref := fmt.Sprintf("mock-prov-%d", seq.Add(1))
		mu.Lock()
		payload["provider_ref"] = ref
		payments = append(payments, payload)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"provider_ref": ref})
	})

	mux.HandleFunc("GET /v1/payments", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		out := append([]map[string]any(nil), payments...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"payments": out})
	})

	mux.HandleFunc("POST /v1/notifications", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		notifications = append(notifications, payload)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	})

	mux.HandleFunc("GET /v1/notifications", func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		out := append([]map[string]any(nil), notifications...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"notifications": out})
	})

	log.Printf("mock-external listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux)) //nolint:gosec // local/E2E mock responder only
}
