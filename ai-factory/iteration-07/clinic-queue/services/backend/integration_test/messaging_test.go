//go:build integration

package integration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	receptionpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func TestMessagingPoisonQueueAndDuplicateDelivery(t *testing.T) {
	if rawBrokerPublisher == nil {
		t.Fatal("raw broker publisher was not captured by bootstrap options")
	}
	ctx := context.Background()

	t.Run("invalid contract goes to dead letter", func(t *testing.T) {
		badEntry := newID("bad-entry")
		badPatient := newID("bad-patient")
		eventID := newID("bad-event")
		payload, err := proto.Marshal(&receptionpb.PatientCalledIntegrationEvent{
			EventId:   eventID,
			EntryId:   badEntry,
			PatientId: badPatient,
			Room:      "",
		})
		if err != nil {
			t.Fatalf("marshal invalid patient called event: %v", err)
		}
		msg := message.NewMessage(newID("bad-msg"), payload)
		msg.Metadata.Set("event_id", eventID)
		if err := rawBrokerPublisher.Publish(receptionpb.TopicPatientCalled, msg); err != nil {
			t.Fatalf("publish invalid patient called event: %v", err)
		}

		var poisoned *message.Message
		waitForCondition(t, "dead-letter message for "+eventID, func() bool {
			for _, candidate := range deadLetterCopies() {
				if candidate.Metadata.Get("event_id") == eventID {
					poisoned = candidate
					return true
				}
			}
			return false
		})
		if poisoned == nil {
			t.Fatalf("dead-letter message for %s not captured", eventID)
		}
		reason := poisoned.Metadata.Get(middleware.ReasonForPoisonedKey)
		if !strings.Contains(reason, "invalid integration contract") {
			t.Fatalf("dead-letter reason = %q, want invalid integration contract", reason)
		}
		if topic := poisoned.Metadata.Get(middleware.PoisonedTopicKey); topic != receptionpb.TopicPatientCalled {
			t.Fatalf("poisoned topic metadata = %q, want %q", topic, receptionpb.TopicPatientCalled)
		}
		var summaryCount int
		if err := testPool.QueryRow(ctx,
			`SELECT COUNT(*) FROM consultation.consultation_summaries WHERE consultation_id = $1`,
			"consultation-"+badEntry).Scan(&summaryCount); err != nil {
			t.Fatalf("count summary for invalid contract: %v", err)
		}
		if summaryCount != 0 {
			t.Fatalf("invalid contract created %d consultation summaries, want 0", summaryCount)
		}
	})

	t.Run("duplicate broker delivery is idempotent", func(t *testing.T) {
		patientID := newID("dupmsg-patient")
		entryID := newID("dupmsg-entry")
		registerPatientOK(t, patientID, "Duplicate Message Patient", "+1555"+newID("dupmsg-phone"))
		checkInOK(t, entryID, patientID, "standard", "duplicate delivery")
		consultationID := "consultation-" + entryID
		event := &receptionpb.PatientCalledIntegrationEvent{
			EventId:   newID("dupmsg-event"),
			EntryId:   entryID,
			PatientId: patientID,
			Room:      "room-dup",
			CalledAt:  timestamppb.Now(),
		}
		payload, err := proto.Marshal(event)
		if err != nil {
			t.Fatalf("marshal patient called event: %v", err)
		}
		for range 2 {
			msg := message.NewMessage(newID("dupmsg-msg"), payload)
			msg.Metadata.Set("event_id", event.GetEventId())
			if err := rawBrokerPublisher.Publish(receptionpb.TopicPatientCalled, msg); err != nil {
				t.Fatalf("publish duplicate patient called event: %v", err)
			}
		}
		waitForConsultationOpened(t, consultationID)
		expectStreamEventCount(t, "consultation", "consultation", consultationID, 1)
		var openedEvents, summaryCount, keyCount int
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*) FROM consultation.events
			WHERE stream_type = 'consultation' AND stream_id = $1 AND event_type = 'ConsultationOpened'`,
			consultationID).Scan(&openedEvents); err != nil {
			t.Fatalf("count ConsultationOpened events: %v", err)
		}
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*) FROM consultation.consultation_summaries WHERE consultation_id = $1`,
			consultationID).Scan(&summaryCount); err != nil {
			t.Fatalf("count consultation summaries: %v", err)
		}
		if err := testPool.QueryRow(ctx, `
			SELECT COUNT(*) FROM infrastructure.encryption_keys
			WHERE scope = 'consultation' AND scope_id = $1 AND revoked_at IS NULL`,
			consultationID).Scan(&keyCount); err != nil {
			t.Fatalf("count consultation keys: %v", err)
		}
		if openedEvents != 1 || summaryCount != 1 || keyCount != 1 {
			t.Fatalf("duplicate delivery produced opened=%d summaries=%d keys=%d, want 1/1/1", openedEvents, summaryCount, keyCount)
		}
	})
}
