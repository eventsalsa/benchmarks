//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/store"

	consultationmessaging "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/messaging"
	consultationprojections "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/projections"
	consultationsubscribers "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/subscribers"
	triageevents "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/events"
)

func TestCompleteAlreadyCompletedConflict(t *testing.T) {
	ticketID, consultationID := setupStartedConsultation(t)

	completeBody := map[string]any{
		"physician_id": "physician-1",
		"disposition":  "discharged",
		"completed_at": time.Now().UTC().Format(time.RFC3339Nano),
	}
	first := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/complete",
		body:   completeBody,
		role:   "Physician",
		actor:  "physician-1",
	})
	if first.Code != http.StatusOK {
		t.Fatalf("complete status = %d, want 200, body = %s", first.Code, first.Body.String())
	}

	repeat := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/complete",
		body:   completeBody,
		role:   "Physician",
		actor:  "physician-1",
	})
	if repeat.Code != http.StatusConflict {
		t.Fatalf("repeat complete status = %d, want 409, body = %s", repeat.Code, repeat.Body.String())
	}
	if got := countStreamEvents(t, "consultation", consultationID); got != 2 {
		t.Fatalf("consultation events = %d, want 2", got)
	}
	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 2 {
		t.Fatalf("triage events = %d, want 2", got)
	}
}

func TestHandOverValidationAndCompletedConflict(t *testing.T) {
	_, consultationID := setupStartedConsultation(t)
	now := time.Now().UTC().Format(time.RFC3339Nano)

	invalidCases := []struct {
		name string
		body map[string]any
	}{
		{
			name: "same physician",
			body: map[string]any{
				"from_physician_id": "physician-1",
				"to_physician_id":   "physician-1",
				"reason":            "shift change",
				"handed_over_at":    now,
			},
		},
		{
			name: "blank reason",
			body: map[string]any{
				"from_physician_id": "physician-1",
				"to_physician_id":   "physician-2",
				"reason":            "   ",
				"handed_over_at":    now,
			},
		},
		{
			name: "zero handed_over_at",
			body: map[string]any{
				"from_physician_id": "physician-1",
				"to_physician_id":   "physician-2",
				"reason":            "shift change",
			},
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(t, requestSpec{
				method: http.MethodPost,
				path:   "/consultations/" + consultationID + "/hand-over",
				body:   tc.body,
				role:   "Physician",
				actor:  "physician-1",
			})
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("invalid hand-over status = %d, want 422, body = %s", rec.Code, rec.Body.String())
			}
		})
	}
	if got := countStreamEvents(t, "consultation", consultationID); got != 1 {
		t.Fatalf("consultation events after invalid hand-overs = %d, want 1", got)
	}

	valid := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/hand-over",
		body: map[string]any{
			"from_physician_id": "physician-1",
			"to_physician_id":   "physician-2",
			"reason":            "shift change",
			"handed_over_at":    now,
		},
		role:  "Physician",
		actor: "physician-1",
	})
	if valid.Code != http.StatusOK {
		t.Fatalf("hand-over status = %d, want 200, body = %s", valid.Code, valid.Body.String())
	}
	if got := countStreamEvents(t, "consultation", consultationID); got != 2 {
		t.Fatalf("consultation events after hand-over = %d, want 2", got)
	}

	complete := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/complete",
		body: map[string]any{
			"physician_id": "physician-2",
			"disposition":  "referred",
			"completed_at": now,
		},
		role:  "Physician",
		actor: "physician-2",
	})
	if complete.Code != http.StatusOK {
		t.Fatalf("complete status = %d, want 200, body = %s", complete.Code, complete.Body.String())
	}

	afterComplete := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/hand-over",
		body: map[string]any{
			"from_physician_id": "physician-2",
			"to_physician_id":   "physician-3",
			"reason":            "shift change",
			"handed_over_at":    time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Physician",
		actor: "physician-2",
	})
	if afterComplete.Code != http.StatusConflict {
		t.Fatalf("hand-over on completed status = %d, want 409, body = %s", afterComplete.Code, afterComplete.Body.String())
	}
	if got := countStreamEvents(t, "consultation", consultationID); got != 3 {
		t.Fatalf("consultation events = %d, want 3", got)
	}

	getResp := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/consultations/" + consultationID,
		role:   "Physician",
		actor:  "physician-1",
	})
	if getResp.Code != http.StatusOK {
		t.Fatalf("get consultation status = %d, want 200, body = %s", getResp.Code, getResp.Body.String())
	}
	var view map[string]any
	if err := json.Unmarshal(getResp.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode consultation: %v", err)
	}
	if view["status"] != "completed" || view["assigned_physician_id"] != "physician-2" {
		t.Fatalf("consultation view = %v", view)
	}
}

func TestDuplicateIntegrationDeliveryIdempotent(t *testing.T) {
	consultationID := newID(t, "consultation-dup")
	patientID := newID(t, "patient-dup-int")
	assessedAt := time.Now().UTC().Truncate(time.Microsecond)
	payload, err := proto.Marshal(&triageevents.PatientTriagedV1{
		TicketId:   consultationID,
		PatientId:  patientID,
		Priority:   "urgent",
		AssessedAt: timestamppb.New(assessedAt),
	})
	if err != nil {
		t.Fatalf("marshal PatientTriagedV1: %v", err)
	}

	publish := func(eventID string) {
		t.Helper()
		msg := message.NewMessage(watermill.NewUUID(), payload)
		msg.Metadata.Set("event_id", eventID)
		msg.Metadata.Set("trace_id", "trace-duplicate-delivery")
		if err := testApp.BrokerPublisher.Publish(triageevents.TopicPatientTriagedV1, msg); err != nil {
			t.Fatalf("publish %s: %v", eventID, err)
		}
	}

	publish("dup-event-1")
	waitForConsultationStatus(t, consultationID, "started")
	publish("dup-event-2")
	time.Sleep(250 * time.Millisecond)

	if got := countStreamEvents(t, "consultation", consultationID); got != 1 {
		t.Fatalf("consultation events after duplicate delivery = %d, want 1", got)
	}
}

func TestMalformedProtobufLandsInDLQ(t *testing.T) {
	malformed := []byte{0xff, 0xff, 0xff, 0xff}

	handler := consultationsubscribers.NewPatientTriagedHandler(testApp.CommandBus)
	err := handler.HandleMessage(message.NewMessage(watermill.NewUUID(), malformed))
	if err == nil {
		t.Fatal("malformed protobuf handler returned nil error")
	}
	if !failure.IsPermanent(err) {
		t.Fatalf("malformed protobuf error should be permanent, got %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dlqCh, err := testApp.BrokerSubscriber.Subscribe(ctx, consultationmessaging.DLQTopic)
	if err != nil {
		t.Fatalf("subscribe DLQ: %v", err)
	}
	msg := message.NewMessage(watermill.NewUUID(), malformed)
	started := time.Now()
	if err := testApp.BrokerPublisher.Publish(triageevents.TopicPatientTriagedV1, msg); err != nil {
		t.Fatalf("publish malformed message: %v", err)
	}

	select {
	case dlqMsg := <-dlqCh:
		if !bytes.Equal(dlqMsg.Payload, malformed) {
			t.Fatalf("DLQ payload = %x, want %x", dlqMsg.Payload, malformed)
		}
		if got := dlqMsg.Metadata.Get(middleware.PoisonedTopicKey); got != triageevents.TopicPatientTriagedV1 {
			t.Fatalf("DLQ poisoned topic = %q, want %q", got, triageevents.TopicPatientTriagedV1)
		}
		reason := dlqMsg.Metadata.Get(middleware.ReasonForPoisonedKey)
		if !strings.Contains(reason, "decode PatientTriagedV1") {
			t.Fatalf("DLQ poison reason = %q, want decode error", reason)
		}
		if elapsed := time.Since(started); elapsed > time.Second {
			t.Fatalf("DLQ delivery took %v, expected immediate permanent failure without retries", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("malformed protobuf message did not reach DLQ")
	}
}

func TestConsultationsProjectionVersionGuard(t *testing.T) {
	_, consultationID := setupStartedConsultation(t)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	complete := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/consultations/" + consultationID + "/complete",
		body: map[string]any{
			"physician_id": "physician-1",
			"disposition":  "discharged",
			"completed_at": now,
		},
		role:  "Physician",
		actor: "physician-1",
	})
	if complete.Code != http.StatusOK {
		t.Fatalf("complete status = %d, want 200, body = %s", complete.Code, complete.Body.String())
	}

	var beforeVersion int64
	var beforeStatus, beforeDisposition string
	if err := testApp.Pool.QueryRow(context.Background(), `
		SELECT version, status, disposition FROM consultations WHERE consultation_id = $1
	`, consultationID).Scan(&beforeVersion, &beforeStatus, &beforeDisposition); err != nil {
		t.Fatalf("load consultation before stale projection: %v", err)
	}
	if beforeVersion != 2 || beforeStatus != "completed" || beforeDisposition != "discharged" {
		t.Fatalf("before stale projection = version %d status %q disposition %q", beforeVersion, beforeStatus, beforeDisposition)
	}

	oldPayload, err := json.Marshal(map[string]any{
		"consultation_id": consultationID,
		"ticket_id":       consultationID,
		"patient_id":      newID(t, "patient-guard-consult"),
		"priority":        "urgent",
		"started_at":      time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		t.Fatalf("marshal stale ConsultationStarted: %v", err)
	}
	projection := consultationprojections.NewConsultationsProjection()
	tx, err := testApp.Pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin projection tx: %v", err)
	}
	if err := projection.Handle(context.Background(), tx, store.PersistedEvent{
		StreamType:    "consultation",
		StreamID:      consultationID,
		StreamVersion: 1,
		EventType:     "ConsultationStarted",
		Payload:       oldPayload,
	}); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("handle stale consultation projection: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit stale consultation projection: %v", err)
	}

	var afterVersion int64
	var afterStatus, afterDisposition string
	if err := testApp.Pool.QueryRow(context.Background(), `
		SELECT version, status, disposition FROM consultations WHERE consultation_id = $1
	`, consultationID).Scan(&afterVersion, &afterStatus, &afterDisposition); err != nil {
		t.Fatalf("load consultation after stale projection: %v", err)
	}
	if afterVersion != beforeVersion || afterStatus != beforeStatus || afterDisposition != beforeDisposition {
		t.Fatalf("stale projection mutated consultation: version=%d status=%q disposition=%q",
			afterVersion, afterStatus, afterDisposition)
	}
}

func setupStartedConsultation(t *testing.T) (ticketID, consultationID string) {
	t.Helper()
	ticketID = newID(t, "ticket-setup")
	consultationID = ticketID
	patientID := newID(t, "patient-setup")

	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Linus Torvalds",
			"contact_phone": "+1-555-0190",
			"complaint":     "Laceration",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("setup check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}
	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "urgent",
			"heart_rate_bpm":  102,
			"temperature_c10": 382,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Nurse",
		actor: "nurse-1",
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("setup assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}
	waitForConsultationStatus(t, consultationID, "started")
	return ticketID, consultationID
}
