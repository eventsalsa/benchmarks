//go:build integration

package integration_test

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"

	transfermessaging "example.com/treasury-ledger/internal/component/transfers/infra/messaging"
)

func assertPoisonMetadata(t *testing.T, metadata map[string]string, transferID string) {
	t.Helper()
	for _, key := range []string{
		"reason_poisoned",
		"topic_poisoned",
		"handler_poisoned",
		"subscriber_poisoned",
		messaging.MetaTraceID,
		messaging.MetaCausationID,
		messaging.MetaEventID,
		transfermessaging.MetaSourceEventID,
		transfermessaging.MetaSourceEventType,
		transfermessaging.MetaSourceEventVersion,
		transfermessaging.MetaSourceStreamType,
		transfermessaging.MetaSourceStreamID,
		transfermessaging.MetaSourceStreamVersion,
		transfermessaging.MetaSourceGlobalPosition,
		transfermessaging.MetaSourceEventCreatedAt,
		transfermessaging.MetaSourceEventMetadata,
	} {
		if metadata[key] == "" {
			t.Fatalf("poison metadata missing %q: %+v", key, metadata)
		}
	}
	if metadata[messaging.MetaEventID] != metadata[transfermessaging.MetaSourceEventID] {
		t.Fatalf("envelope event id %q does not match source event id %q", metadata[messaging.MetaEventID], metadata[transfermessaging.MetaSourceEventID])
	}
	if metadata[transfermessaging.MetaSourceEventType] != "TransferSettled" ||
		metadata[transfermessaging.MetaSourceEventVersion] != "1" ||
		metadata[transfermessaging.MetaSourceStreamType] != "Transfer" ||
		metadata[transfermessaging.MetaSourceStreamID] != transferID ||
		metadata[transfermessaging.MetaSourceStreamVersion] != "2" {
		t.Fatalf("unexpected source event identity metadata: %+v", metadata)
	}
	if position, err := strconv.ParseInt(metadata[transfermessaging.MetaSourceGlobalPosition], 10, 64); err != nil || position <= 0 {
		t.Fatalf("source global position = %q, want positive integer", metadata[transfermessaging.MetaSourceGlobalPosition])
	}
	if _, err := time.Parse(time.RFC3339Nano, metadata[transfermessaging.MetaSourceEventCreatedAt]); err != nil {
		t.Fatalf("source event created_at = %q is not RFC3339Nano: %v", metadata[transfermessaging.MetaSourceEventCreatedAt], err)
	}
	if !json.Valid([]byte(metadata[transfermessaging.MetaSourceEventMetadata])) {
		t.Fatalf("source event metadata = %q is not valid JSON", metadata[transfermessaging.MetaSourceEventMetadata])
	}
}
