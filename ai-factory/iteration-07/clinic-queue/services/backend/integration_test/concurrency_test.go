//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestParallelOptimisticConcurrencyConflict(t *testing.T) {
	patientID := occIDPrefix + newID("patient")
	registerPatientOK(t, patientID, "Parallel Patient", "+1555777000")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	token := bearerToken(t, rest.RoleReceptionist)
	url := testServer.URL + "/v1/patients/" + patientID + "/contact"

	type result struct {
		status int
		body   string
		err    error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		phone := fmt.Sprintf("+15557770%02d", i+1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := fmt.Sprintf(`{"contact_phone":%q,"updated_at":%q}`, phone, nowTimestamp())
			req, err := http.NewRequestWithContext(ctx, http.MethodPatch, url, strings.NewReader(body))
			if err != nil {
				results <- result{err: err}
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+token)
			resp, err := testClient.Do(req)
			if err != nil {
				results <- result{err: err}
				return
			}
			defer resp.Body.Close()
			payload, readErr := io.ReadAll(resp.Body)
			results <- result{status: resp.StatusCode, body: string(payload), err: readErr}
		}()
	}
	wg.Wait()
	close(results)

	statuses := make([]int, 0, 2)
	for res := range results {
		if res.err != nil {
			t.Fatalf("parallel request failed: %v", res.err)
		}
		statuses = append(statuses, res.status)
		if res.status == http.StatusConflict && !strings.Contains(res.body, `"conflict"`) {
			t.Fatalf("unexpected conflict body: %s", res.body)
		}
	}
	sort.Ints(statuses)
	if len(statuses) != 2 || statuses[0] != http.StatusNoContent || statuses[1] != http.StatusConflict {
		t.Fatalf("parallel OCC statuses = %v, want [204 409]", statuses)
	}
}
