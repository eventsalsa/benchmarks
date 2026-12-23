//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func TestConsultationDuplicateRegistrationContractIdempotent(t *testing.T) {
	env := newTestEnv(t, bootstrap.Hooks{})
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	subscriber, ok := env.app.RawPublisher().(message.Subscriber)
	if !ok {
		t.Fatalf("raw publisher does not implement subscriber")
	}
	poisonMessages, err := subscriber.Subscribe(ctx, "eventsalsa.poison")
	if err != nil {
		t.Fatalf("subscribe poison topic: %v", err)
	}
	poisonReceived := make(chan *message.Message, 1)
	go func() {
		select {
		case poisonMsg, ok := <-poisonMessages:
			if !ok || poisonMsg == nil {
				return
			}
			poisonReceived <- poisonMsg
			poisonMsg.Ack()
		case <-time.After(5 * time.Second):
		}
	}()

	patientID := unique("duplicate-contract")
	firstEventID := uuid.NewString()
	firstPayload := sealedRegistrationContractPayload(t, env.cfg, firstEventID, patientID, "Duplicate Patient", "1991-02-03", patientID+"@example.com", "555-7777")
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, firstEventID, firstPayload)
	waitForConsultationPatient(env, patientID, "registered")

	secondEventID := uuid.NewString()
	secondPayload := sealedRegistrationContractPayload(t, env.cfg, secondEventID, patientID, "Changed Name", "1991-02-03", patientID+"@example.com", "555-7777")
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, secondEventID, secondPayload)

	select {
	case poisonMsg := <-poisonReceived:
		t.Fatalf("duplicate registration contract routed to poison: %s", string(poisonMsg.Payload))
	case <-time.After(400 * time.Millisecond):
	}

	var eventCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM consultation.events WHERE stream_id = $1`, patientID).Scan(&eventCount); err != nil {
		t.Fatalf("count duplicate contract events: %v", err)
	}
	if eventCount != 1 {
		t.Fatalf("duplicate registration appended event: count=%d, want 1", eventCount)
	}
	var profile struct {
		FullName string `json:"fullName"`
	}
	env.mustJSON(http.MethodGet, "/consultation-patients/"+patientID, clinicianToken, nil, nil, http.StatusOK, &profile)
	if profile.FullName != "Duplicate Patient" {
		t.Fatalf("duplicate registration changed profile: %+v", profile)
	}
}
