//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"clinicqueue.dev/backend/internal/bootstrap"
)

func TestConsultationErasureSerializesWithConcurrentRecording(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	for i := 0; i < 3; i++ {
		patientID := unique(fmt.Sprintf("race-%d", i))
		env.registerPatient(patientID, "Race Patient", "1985-06-07", patientID+"@example.com", "555-1212")
		waitForConsultationPatient(env, patientID, "registered")

		recordStatuses := make(chan int, 1)
		eraseStatuses := make(chan int, 1)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			status, _ := env.request(http.MethodPost, "/consultations", clinicianToken, map[string]any{
				"consultationId": unique("race-consult"), "patientId": patientID, "clinicianId": "clinician-1",
				"notes": "race notes", "diagnosis": "race diagnosis",
			}, nil)
			recordStatuses <- status
		}()
		go func() {
			defer wg.Done()
			status, _ := env.request(http.MethodDelete, "/patients/"+patientID, privacyToken, nil, nil)
			eraseStatuses <- status
		}()
		wg.Wait()
		close(recordStatuses)
		close(eraseStatuses)
		recordStatus := <-recordStatuses
		eraseStatus := <-eraseStatuses
		if eraseStatus != http.StatusNoContent {
			t.Fatalf("concurrent erase status = %d, want 204", eraseStatus)
		}
		if recordStatus != http.StatusCreated && recordStatus != http.StatusGone {
			t.Fatalf("concurrent record status = %d, want 201 or 410", recordStatus)
		}
		waitForConsultationErasure(env, patientID)

		var summaries, keys, tombstones int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.consultation_summaries WHERE patient_id = $1`, patientID).Scan(&summaries); err != nil {
			t.Fatalf("query summaries: %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&keys); err != nil {
			t.Fatalf("query keys: %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.encryption_keys_tombstones WHERE scope = 'consultation.patient' AND scope_id = $1`, patientID).Scan(&tombstones); err != nil {
			t.Fatalf("query tombstones: %v", err)
		}
		if summaries != 0 || keys != 0 || tombstones != 1 {
			t.Fatalf("concurrent erasure state summaries=%d keys=%d tombstones=%d, want 0/0/1", summaries, keys, tombstones)
		}
	}
}
