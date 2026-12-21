//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func waitForCondition(t *testing.T, description string, fn func() bool) {
	t.Helper()
	waitForConditionWithin(t, 10*time.Second, description, fn)
}

func waitForConditionWithin(t *testing.T, timeout time.Duration, description string, fn func() bool) time.Duration {
	t.Helper()
	started := time.Now()
	deadline := started.Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			elapsed := time.Since(started)
			if elapsed > timeout {
				t.Fatalf("%s took %s, exceeding SLA %s", description, elapsed, timeout)
			}
			return elapsed
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", timeout, description)
	return 0
}

func waitForConsultationOpened(t *testing.T, consultationID string) {
	t.Helper()
	waitForConsultationOpenedWithin(t, consultationID, 10*time.Second)
}

func waitForConsultationOpenedWithin(t *testing.T, consultationID string, timeout time.Duration) time.Duration {
	t.Helper()
	return waitForConditionWithin(t, timeout, "consultation "+consultationID+" opened", func() bool {
		var count int
		if err := testPool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM consultation.consultation_summaries WHERE consultation_id = $1`, consultationID).Scan(&count); err != nil {
			return false
		}
		return count > 0
	})
}

func waitForSummaryRedacted(t *testing.T, consultationID string) {
	t.Helper()
	waitForSummaryRedactedWithin(t, consultationID, 10*time.Second)
}

func waitForSummaryRedactedWithin(t *testing.T, consultationID string, timeout time.Duration) time.Duration {
	t.Helper()
	return waitForConditionWithin(t, timeout, "consultation "+consultationID+" redacted", func() bool {
		var redacted bool
		if err := testPool.QueryRow(context.Background(),
			`SELECT redacted FROM consultation.consultation_summaries WHERE consultation_id = $1`, consultationID).Scan(&redacted); err != nil {
			return false
		}
		return redacted
	})
}

func expectStreamEventCount(t *testing.T, schema, streamType, streamID string, want int) {
	t.Helper()
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s.events WHERE stream_type = $1 AND stream_id = $2`, schema)
	if err := testPool.QueryRow(context.Background(), query, streamType, streamID).Scan(&count); err != nil {
		t.Fatalf("count %s.%s events for %s: %v", schema, streamType, streamID, err)
	}
	if count != want {
		t.Fatalf("%s.%s event count for %s = %d, want %d", schema, streamType, streamID, count, want)
	}
}

func waitForTraceNode(t *testing.T, flowKey, name string) {
	t.Helper()
	waitForCondition(t, "trace node "+name+" in flow "+flowKey, func() bool {
		for _, node := range testRec.RawNodes() {
			if node.FlowKey == flowKey && node.Name == name {
				return true
			}
		}
		return false
	})
}

func setupOpenedConsultation(t *testing.T, prefix string) (patientID, entryID, consultationID string) {
	t.Helper()
	patientID = newID(prefix + "-patient")
	entryID = newID(prefix + "-entry")
	registerPatientOK(t, patientID, "Patient "+prefix, "+1555"+newID("phone"))
	checkInOK(t, entryID, patientID, "standard", "checkup")
	callQueueEntryOK(t, entryID, "room-1")
	consultationID = "consultation-" + entryID
	waitForConsultationOpened(t, consultationID)
	return patientID, entryID, consultationID
}
