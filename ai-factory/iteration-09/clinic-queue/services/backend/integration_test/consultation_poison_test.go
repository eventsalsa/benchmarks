//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func TestConsultationMalformedContractGoesToPoison(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	subscriber, ok := env.app.RawPublisher().(message.Subscriber)
	if !ok {
		t.Fatalf("raw publisher does not implement subscriber")
	}
	poisonMessages, err := subscriber.Subscribe(context.Background(), "eventsalsa.poison")
	if err != nil {
		t.Fatalf("subscribe poison topic: %v", err)
	}
	poisonEventID := uuid.NewString()
	msg := message.NewMessage(poisonEventID, []byte("not-a-protobuf"))
	meta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        events.PatientRegisteredType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     "poison-trace",
		CausationID: poisonEventID,
		EventID:     poisonEventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := meta.ApplyToMap(msg.Metadata); err != nil {
		t.Fatalf("apply poison metadata: %v", err)
	}
	received := make(chan *message.Message, 1)
	go func() {
		select {
		case poisonMsg := <-poisonMessages:
			received <- poisonMsg
			poisonMsg.Ack()
		case <-time.After(5 * time.Second):
		}
	}()
	if err := env.app.RawPublisher().Publish(events.PatientRegisteredTopic, msg); err != nil {
		t.Fatalf("publish malformed contract: %v", err)
	}
	select {
	case poisonMsg := <-received:
		if poisonMsg == nil || string(poisonMsg.Payload) != "not-a-protobuf" {
			t.Fatalf("unexpected poison message: %+v", poisonMsg)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("malformed contract was not routed to poison topic")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	var payload, metadataRaw []byte
	if err := pool.QueryRow(ctx, `
		SELECT payload, metadata FROM consultation.poison_messages
		WHERE topic = $1 AND message_uuid = $2`,
		"eventsalsa.poison", poisonEventID).Scan(&payload, &metadataRaw); err != nil {
		t.Fatalf("query durable poison message: %v", err)
	}
	if string(payload) != "not-a-protobuf" {
		t.Fatalf("durable poison payload = %q", string(payload))
	}
	var metadata map[string]string
	if err := json.Unmarshal(metadataRaw, &metadata); err != nil {
		t.Fatalf("unmarshal poison metadata: %v", err)
	}
	if metadata[middleware.PoisonedTopicKey] != events.PatientRegisteredTopic ||
		metadata[messaging.MetaEventID] != poisonEventID {
		t.Fatalf("unexpected durable poison metadata: %v", metadata)
	}
}

func TestConsultationMissingContractTimestampGoesToDurablePoison(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	patientID := unique("missing-ts")
	eventID := uuid.NewString()
	payload := sealedRegistrationContractPayloadWithoutTimestamp(
		t, env.cfg, eventID, patientID, "Missing Timestamp", "1980-01-02", patientID+"@example.com", "555-1111",
	)
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, eventID, payload)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()
	var storedPayload, metadataRaw []byte
	if err := pool.QueryRow(ctx, `
		SELECT payload, metadata FROM consultation.poison_messages
		WHERE topic = $1 AND message_uuid = $2`,
		"eventsalsa.poison", eventID).Scan(&storedPayload, &metadataRaw); err != nil {
		t.Fatalf("query durable poison message: %v", err)
	}
	if !bytes.Equal(storedPayload, payload) {
		t.Fatalf("durable poison payload does not match contract ciphertext")
	}
	if containsPlaintext(storedPayload, "Missing Timestamp", patientID+"@example.com", "555-1111") {
		t.Fatalf("durable poison payload leaked plaintext")
	}
	var metadata map[string]string
	if err := json.Unmarshal(metadataRaw, &metadata); err != nil {
		t.Fatalf("unmarshal poison metadata: %v", err)
	}
	if metadata[middleware.PoisonedTopicKey] != events.PatientRegisteredTopic ||
		!strings.Contains(metadata[middleware.ReasonForPoisonedKey], "registered_at") {
		t.Fatalf("unexpected durable poison metadata: %v", metadata)
	}
	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_id = $1`, patientID).Scan(&eventCount); err != nil {
		t.Fatalf("count consultation events: %v", err)
	}
	if eventCount != 0 {
		t.Fatalf("missing timestamp contract appended %d events, want 0", eventCount)
	}
}

func TestPoisonReplayIsDurableAndIdempotent(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	patientID := unique("poison-replay")
	eventID := uuid.NewString()
	payload := erasedContractPayload(t, patientID, time.Now().UTC())
	msg := message.NewMessage(eventID, payload)
	meta := messaging.Envelope{
		Kind:        messaging.KindEvent,
		Scope:       messaging.ScopeContract,
		Type:        events.PatientErasedType,
		BC:          events.ProducerBC,
		ContentType: messaging.ContentTypeProtobuf,
		TraceID:     "poison-replay",
		CausationID: eventID,
		EventID:     eventID,
		Encryption:  messaging.EncryptionNone,
	}
	if err := meta.ApplyToMap(msg.Metadata); err != nil {
		t.Fatalf("apply replay metadata: %v", err)
	}
	msg.Metadata.Set(middleware.PoisonedTopicKey, events.PatientErasedTopic)
	metadataRaw, err := json.Marshal(msg.Metadata)
	if err != nil {
		t.Fatalf("marshal replay metadata: %v", err)
	}
	poisonID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO consultation.poison_messages
			(id, topic, message_uuid, metadata, payload, status, created_at)
		VALUES ($1::uuid, $2, $3, $4, $5, 'pending', NOW())`,
		poisonID, "eventsalsa.poison", eventID, metadataRaw, payload); err != nil {
		t.Fatalf("insert replayable poison message: %v", err)
	}

	messages, err := env.app.ListPoisonMessages(ctx, 100)
	if err != nil {
		t.Fatalf("list poison messages: %v", err)
	}
	found := false
	for _, item := range messages {
		if item.ID == poisonID {
			found = true
			if item.Status != "pending" || !bytes.Equal(item.Payload, payload) || item.Metadata[middleware.PoisonedTopicKey] != events.PatientErasedTopic {
				t.Fatalf("unexpected listed poison message: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("inserted poison message not listed")
	}

	count, err := env.app.ReplayPoison(ctx, poisonID)
	if err != nil || count != 1 {
		t.Fatalf("ReplayPoison = %d, %v; want 1, nil", count, err)
	}
	waitForConsultationPatient(env, patientID, "erased")
	var status string
	var replayCount int
	var replayedAtSet bool
	if err := pool.QueryRow(ctx, `
		SELECT status, replay_count, replayed_at IS NOT NULL
		FROM consultation.poison_messages WHERE id = $1::uuid`, poisonID).Scan(&status, &replayCount, &replayedAtSet); err != nil {
		t.Fatalf("query replayed poison message: %v", err)
	}
	if status != "replayed" || replayCount != 1 || !replayedAtSet {
		t.Fatalf("poison state status=%q replay_count=%d replayed_at_set=%v", status, replayCount, replayedAtSet)
	}
	count, err = env.app.ReplayPoison(ctx, poisonID)
	if err != nil || count != 0 {
		t.Fatalf("second ReplayPoison = %d, %v; want 0, nil", count, err)
	}
	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_id = $1`, patientID).Scan(&eventCount); err != nil {
		t.Fatalf("count consultation patient events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("replay appended %d events, want 1", eventCount)
	}
}
