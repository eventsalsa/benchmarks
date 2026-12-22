package messaging_test

import (
	"bytes"
	"testing"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"

	"clinic-queue/backend/internal/component/reception/infra/messaging"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

func TestBuildContractAADMatchesCanonicalAndExcludesTopic(t *testing.T) {
	eventID := "evt-42"
	contractType := publicevents.ContractTypePatientCalledV1

	got, err := messaging.BuildContractAAD(eventID, contractType)
	if err != nil {
		t.Fatalf("build contract AAD: %v", err)
	}
	want, err := cqrsmessaging.BuildAAD(eventID, contractType, publicevents.ProducerBC)
	if err != nil {
		t.Fatalf("build canonical AAD: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("contract AAD does not match canonical topic-independent AAD")
	}
	if bytes.Contains(got, []byte(publicevents.TopicPatientCalledV1)) {
		t.Fatalf("AAD must not include the topic name")
	}
}

func TestNewContractMetadataAndMessageUseEncryptionNone(t *testing.T) {
	metadata, err := messaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-42",
		"trace-42",
		"cause-42",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	if got := metadata.Get(cqrsmessaging.MetaEncryption); got != string(cqrsmessaging.EncryptionNone) {
		t.Fatalf("MetaEncryption = %q, want %q", got, cqrsmessaging.EncryptionNone)
	}
	parsed, err := cqrsmessaging.ParseFromMap(map[string]string(metadata))
	if err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	if parsed.Encryption != cqrsmessaging.EncryptionNone ||
		parsed.TraceID != "trace-42" ||
		parsed.CausationID != "cause-42" ||
		parsed.EventID != "evt-42" ||
		parsed.Type != publicevents.ContractTypePatientCalledV1 {
		t.Fatalf("unexpected parsed metadata: %+v", parsed)
	}

	msg := messaging.NewContractMessage("evt-42", []byte("payload"), metadata)
	if msg.UUID != "evt-42" {
		t.Fatalf("message UUID = %q, want evt-42", msg.UUID)
	}
	if !bytes.Equal(msg.Payload, []byte("payload")) {
		t.Fatalf("unexpected payload: %q", msg.Payload)
	}
	if msg.Metadata.Get(cqrsmessaging.MetaEncryption) != string(cqrsmessaging.EncryptionNone) {
		t.Fatalf("message metadata lost encryption none")
	}
}
