//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
	"uuid"

	"eventsalsa.dev/choreo"
)

type siblingReturnResult struct {
	status int
	body   []byte
	err    error
}

func TestSiblingReturnsParityRoots(t *testing.T) {
	resetDB(t)

	const (
		siblingCount       = 3
		dailyFee     int64 = 120
		maxDays      int64 = 1
	)
	copyIDList := make([]string, siblingCount)
	for i := 0; i < siblingCount; i++ {
		copyID := newUUID()
		copyIDList[i] = copyID
		mustRegisterCopy(t, copyID, "isbn-sibling", "Sibling Copy", dailyFee, maxDays)
		mustCheckoutCopy(t, copyID, patronAToken, "co-sibling-"+copyID, testBaseTime)
	}

	returnedAt := testBaseTime.Add(25 * time.Hour)
	results := make(chan siblingReturnResult, siblingCount)
	for i := 0; i < siblingCount; i++ {
		copyID := copyIDList[i]
		returnRef := "ret-sibling-" + copyID
		go func() {
			payload, err := json.Marshal(returnCopyBody{
				ReturnRef:  returnRef,
				ReturnedAt: &returnedAt,
			})
			if err != nil {
				results <- siblingReturnResult{err: err}
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), httpTimeout)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, testServer.URL+"/v1/copies/"+copyID+"/returns", bytes.NewReader(payload))
			if err != nil {
				results <- siblingReturnResult{err: err}
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+patronAToken)
			req.Header.Set(traceFlowKeyHeader, flowSiblingReturns)
			resp, err := testClient.Do(req)
			if err != nil {
				results <- siblingReturnResult{err: err}
				return
			}
			defer resp.Body.Close()
			body, readErr := io.ReadAll(resp.Body)
			results <- siblingReturnResult{status: resp.StatusCode, body: body, err: readErr}
		}()
	}
	for i := 0; i < siblingCount; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("sibling ReturnCopy request %d failed: %v", i, result.err)
		}
		expectStatus(t, http.MethodPost, "/v1/copies/{copyId}/returns", result.status, http.StatusOK, result.body)
		entry := decodeJSON[catalogEntryBody](t, result.body)
		if entry.Status != "available" {
			t.Fatalf("sibling ReturnCopy %d status = %q, want available", i, entry.Status)
		}
	}

	fees := waitForLateFees(t, siblingCount)
	if len(fees) != siblingCount {
		t.Fatalf("late fee count = %d, want %d", len(fees), siblingCount)
	}
	for _, fee := range fees {
		if fee.DaysLate != 1 || fee.AmountCents != dailyFee {
			t.Fatalf("sibling fee days/amount = %d/%d, want 1/%d", fee.DaysLate, fee.AmountCents, dailyFee)
		}
	}

	snapshot := waitForSiblingTrace(t)
	commandIDs := make(map[string]bool)
	flowCount := 0
	for _, flow := range snapshot.Flows {
		if flow.FlowKey != flowSiblingReturns || flow.BC != traceBC || flow.Name != "ReturnCopy" {
			continue
		}
		flowCount++
		if flow.Outcome != choreo.OutcomeSucceeded {
			t.Fatalf("sibling flow %s outcome = %q, want succeeded", flow.TraceID, flow.Outcome)
		}
		anchor := findNodeByID(snapshot.Nodes, flow.AnchorNodeID)
		if anchor == nil {
			t.Fatalf("sibling flow %s missing anchor node %s", flow.TraceID, flow.AnchorNodeID)
		}
		rawCommandID, ok := anchor.Metadata["commandId"].(string)
		if !ok || rawCommandID == "" {
			t.Fatalf("sibling flow %s command node metadata = %+v, want commandId", flow.TraceID, anchor.Metadata)
		}
		if _, err := uuid.Parse(rawCommandID); err != nil {
			t.Fatalf("sibling commandId %q is not a UUID: %v", rawCommandID, err)
		}
		if commandIDs[rawCommandID] {
			t.Fatalf("duplicate sibling commandId %q across sibling roots", rawCommandID)
		}
		commandIDs[rawCommandID] = true
		if findNode(snapshot.Nodes, flow.TraceID, choreo.KindEvent, "LoanReturnedLate") == nil {
			t.Fatalf("sibling flow %s missing LoanReturnedLate event", flow.TraceID)
		}
		if findNode(snapshot.Nodes, flow.TraceID, choreo.KindPolicy, "LateFeePolicy") == nil {
			t.Fatalf("sibling flow %s missing LateFeePolicy policy", flow.TraceID)
		}
		if findNode(snapshot.Nodes, flow.TraceID, choreo.KindEvent, "LateFeeAssessed") == nil {
			t.Fatalf("sibling flow %s missing LateFeeAssessed event", flow.TraceID)
		}
	}
	if flowCount != siblingCount {
		t.Fatalf("sibling-returns flows = %d, want %d", flowCount, siblingCount)
	}
	if len(commandIDs) != siblingCount {
		t.Fatalf("distinct sibling commandIds = %d, want %d", len(commandIDs), siblingCount)
	}
}

func waitForSiblingTrace(t *testing.T) *choreo.Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		snapshot, err := testRec.Compile()
		if err == nil {
			complete := 0
			for _, flow := range snapshot.Flows {
				if flow.FlowKey != flowSiblingReturns || flow.BC != traceBC || flow.Name != "ReturnCopy" {
					continue
				}
				if findNode(snapshot.Nodes, flow.TraceID, choreo.KindEvent, "LateFeeAssessed") != nil {
					complete++
				}
			}
			if complete == 3 {
				return snapshot
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for 3 complete sibling ReturnCopy traces")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func findNodeByID(nodes []choreo.Node, id string) *choreo.Node {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}

func findNode(nodes []choreo.Node, traceID string, kind choreo.NodeKind, name string) *choreo.Node {
	for i := range nodes {
		if nodes[i].TraceID == traceID && nodes[i].Kind == kind && nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}
