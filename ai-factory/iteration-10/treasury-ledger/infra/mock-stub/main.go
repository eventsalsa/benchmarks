package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
)

type notification struct {
	TransferID string `json:"transfer_id"`
	CustomerID string `json:"customer_id"`
	Kind       string `json:"kind"`
	Reason     string `json:"reason,omitempty"`
}

func main() {
	var (
		mu      sync.Mutex
		notifs  []notification
		counter atomic.Int64
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/payouts", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		n := counter.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"provider_reference": fmt.Sprintf("prov-stub-%d", n),
		})
	})
	mux.HandleFunc("/notifications", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			var n notification
			if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			notifs = append(notifs, n)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "recorded"})
		case http.MethodGet:
			mu.Lock()
			out := append([]notification(nil), notifs...)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"notifications": out})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})

	log.Println("mock-stub listening on :18290")
	log.Fatal(http.ListenAndServe(":18290", mux))
}
