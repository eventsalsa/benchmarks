//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	consultationv1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
	consultationpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	consultationprojections "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/projections"
	consultationpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func followUpTimestamps() (scheduledAt, scheduledFor time.Time) {
	base := time.Now().UTC().Truncate(time.Second)
	return base, base.Add(24 * time.Hour)
}

func formatFollowUpTime(t time.Time) string {
	return t.Format(time.RFC3339Nano)
}

func expectFollowUpRowCount(t *testing.T, followUpID string, want int) {
	t.Helper()
	var count int
	if err := testPool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM consultation.follow_up_schedule WHERE follow_up_id = $1`,
		followUpID).Scan(&count); err != nil {
		t.Fatalf("count follow_up_schedule row for %s: %v", followUpID, err)
	}
	if count != want {
		t.Fatalf("follow_up_schedule row count for %s = %d, want %d", followUpID, count, want)
	}
}

func followUpSnapshotCount(t *testing.T, followUpID string) int {
	t.Helper()
	var count int
	if err := testPool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM consultation.snapshots
		WHERE stream_type = 'follow_up' AND stream_id = $1`, followUpID).Scan(&count); err != nil {
		t.Fatalf("count follow-up snapshots for %s: %v", followUpID, err)
	}
	return count
}

func newFollowUpTestAggregateStore(t *testing.T, withProjection bool) *consultationpersistence.AggregateStore[domain.FollowUp, consultationv1.Event] {
	t.Helper()
	raw := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("consultation.events"),
		storepostgres.WithStreamHeadsTable("consultation.stream_heads"),
	))
	snapshots := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("consultation.snapshots"),
	))
	keyStore, env := testCrypto(t)
	codec, err := consultationpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		t.Fatalf("consultation event codec: %v", err)
	}
	var projections []cqrspostgres.Projection
	if withProjection {
		projections = []cqrspostgres.Projection{consultationprojections.NewFollowUpSchedule()}
	}
	agg, err := consultationpersistence.NewAggregateStore[domain.FollowUp, consultationv1.Event](consultationpersistence.AggregateConfig[domain.FollowUp, consultationv1.Event]{
		Initial:       domain.InitialFollowUp,
		Evolve:        domain.EvolveFollowUp,
		DB:            testPool,
		EventStore:    raw,
		StreamType:    "follow_up",
		Codec:         codec,
		SnapshotStore: snapshots,
		SnapshotCodec: consultationpersistence.NewFollowUpSnapshotCodec(keyStore, env),
		Projections:   projections,
	})
	if err != nil {
		t.Fatalf("follow-up aggregate store: %v", err)
	}
	return agg
}

func TestDeclaredFollowUpScenarioFlows(t *testing.T) {
	t.Run("schedule-and-cancel-follow-up", func(t *testing.T) {
		patientID := newID("fu-sched-patient")
		registerPatientOK(t, patientID, "Follow Up Patient", "+1555"+newID("fu-phone"))
		consultationID := newID("consultation")
		followUpID := newID("follow-up")
		scheduledAt, scheduledFor := followUpTimestamps()

		expectStatus(t, scheduleFollowUpHTTP(t,
			"schedule-and-cancel-follow-up",
			followUpID, consultationID, patientID,
			formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
			"rest and hydrate",
		), http.StatusCreated)
		waitForTraceNode(t, "schedule-and-cancel-follow-up", "ScheduleFollowUp")
		waitForTraceNode(t, "schedule-and-cancel-follow-up", "FollowUpScheduled")
		waitForTraceNode(t, "schedule-and-cancel-follow-up", "follow_up_schedule")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 1)
		expectFollowUpRowCount(t, followUpID, 1)

		expectStatus(t, cancelFollowUpHTTP(t,
			"schedule-and-cancel-follow-up",
			followUpID, "patient_recovered", nowTimestamp(),
		), http.StatusNoContent)
		waitForTraceNode(t, "schedule-and-cancel-follow-up", "CancelFollowUp")
		waitForTraceNode(t, "schedule-and-cancel-follow-up", "FollowUpCancelled")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 2)

		view := getFollowUpJSON(t, followUpID)
		if view["follow_up_id"] != followUpID ||
			view["consultation_id"] != consultationID ||
			view["patient_id"] != patientID ||
			view["status"] != "cancelled" ||
			view["reason_code"] != "patient_recovered" ||
			view["instructions"] != "rest and hydrate" ||
			view["patient_erased"] != false {
			t.Fatalf("unexpected follow-up view: %+v", view)
		}
	})

	t.Run("schedule-follow-up-duplicate-noop", func(t *testing.T) {
		patientID := newID("fu-dup-patient")
		registerPatientOK(t, patientID, "Duplicate Follow Up", "+1555"+newID("fu-phone"))
		consultationID := newID("consultation")
		followUpID := newID("follow-up")
		scheduledAt, scheduledFor := followUpTimestamps()
		scheduledForText := formatFollowUpTime(scheduledFor)
		scheduledAtText := formatFollowUpTime(scheduledAt)

		expectStatus(t, scheduleFollowUpHTTP(t, "",
			followUpID, consultationID, patientID, scheduledForText, scheduledAtText, "follow up plan",
		), http.StatusCreated)
		expectStatus(t, scheduleFollowUpHTTP(t,
			"schedule-follow-up-duplicate-noop",
			followUpID, consultationID, patientID, scheduledForText, scheduledAtText, "follow up plan",
		), http.StatusCreated)
		waitForTraceNode(t, "schedule-follow-up-duplicate-noop", "ScheduleFollowUp")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 1)
		expectFollowUpRowCount(t, followUpID, 1)
	})

	t.Run("schedule-follow-up-invalid-rejected", func(t *testing.T) {
		patientID := newID("fu-invalid-patient")
		registerPatientOK(t, patientID, "Invalid Follow Up", "+1555"+newID("fu-phone"))
		consultationID := newID("consultation")
		followUpID := newID("follow-up")
		scheduledAt, scheduledFor := followUpTimestamps()

		requireErrorBody(t, scheduleFollowUpHTTP(t,
			"schedule-follow-up-invalid-rejected",
			followUpID, consultationID, patientID,
			formatFollowUpTime(scheduledAt), formatFollowUpTime(scheduledFor),
			"rest",
		), http.StatusBadRequest, "invalid_request")
		waitForTraceNode(t, "schedule-follow-up-invalid-rejected", "ScheduleFollowUp")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 0)
		expectFollowUpRowCount(t, followUpID, 0)
	})

	t.Run("schedule-follow-up-erased-patient-rejected", func(t *testing.T) {
		patientID := newID("fu-erased-patient")
		registerPatientOK(t, patientID, "Erased Follow Up", "+1555"+newID("fu-phone"))
		expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
		consultationID := newID("consultation")
		followUpID := newID("follow-up")
		scheduledAt, scheduledFor := followUpTimestamps()

		requireErrorBody(t, scheduleFollowUpHTTP(t,
			"schedule-follow-up-erased-patient-rejected",
			followUpID, consultationID, patientID,
			formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
			"rest",
		), http.StatusGone, "patient_erased")
		waitForTraceNode(t, "schedule-follow-up-erased-patient-rejected", "ScheduleFollowUp")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 0)
		expectFollowUpRowCount(t, followUpID, 0)
	})

	t.Run("cancel-follow-up-duplicate-noop", func(t *testing.T) {
		patientID := newID("fu-cancel-noop-patient")
		registerPatientOK(t, patientID, "Cancel Duplicate Follow Up", "+1555"+newID("fu-phone"))
		consultationID := newID("consultation")
		followUpID := newID("follow-up")
		scheduledAt, scheduledFor := followUpTimestamps()

		expectStatus(t, scheduleFollowUpHTTP(t, "",
			followUpID, consultationID, patientID,
			formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
			"follow up plan",
		), http.StatusCreated)
		expectStatus(t, cancelFollowUpHTTP(t, "", followUpID, "patient_recovered", nowTimestamp()), http.StatusNoContent)
		expectStatus(t, cancelFollowUpHTTP(t,
			"cancel-follow-up-duplicate-noop",
			followUpID, "patient_recovered", nowTimestamp(),
		), http.StatusNoContent)
		waitForTraceNode(t, "cancel-follow-up-duplicate-noop", "CancelFollowUp")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 2)
		expectFollowUpRowCount(t, followUpID, 1)
	})
}

func TestFollowUpPatientKeyGuards(t *testing.T) {
	ctx := context.Background()

	t.Run("unknown patient returns 404", func(t *testing.T) {
		followUpID := newID("fu-unknown")
		consultationID := newID("consultation")
		unknownPatient := newID("unknown-patient")
		scheduledAt, scheduledFor := followUpTimestamps()

		requireErrorBody(t, scheduleFollowUpHTTP(t, "",
			followUpID, consultationID, unknownPatient,
			formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
			"rest",
		), http.StatusNotFound, "not_found")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 0)
		expectFollowUpRowCount(t, followUpID, 0)

		directFollowUpID := newID("fu-unknown-direct")
		err := testApp.CommandBus.Dispatch(ctx, &consultationpb.ScheduleFollowUp{
			FollowUpId:     directFollowUpID,
			ConsultationId: consultationID,
			PatientId:      unknownPatient,
			ScheduledFor:   timestamppb.New(scheduledFor),
			Instructions:   "rest",
			ScheduledAt:    timestamppb.New(scheduledAt),
		})
		assertErrorIs(t, err, consultationpb.ErrPatientNotFound)
		assertErrorNotIs(t, err, encryption.ErrKeyDestroyed, consultationpb.ErrPatientErased)
		if !command.IsRejected(err) {
			t.Fatalf("unknown patient schedule was not classified as command rejection: %v", err)
		}
		expectStreamEventCount(t, "consultation", "follow_up", directFollowUpID, 0)
		expectFollowUpRowCount(t, directFollowUpID, 0)
	})

	t.Run("erased patient returns 410", func(t *testing.T) {
		patientID := newID("fu-erased-guard-patient")
		registerPatientOK(t, patientID, "Erased Guard", "+1555"+newID("fu-phone"))
		expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)

		followUpID := newID("fu-erased-guard")
		consultationID := newID("consultation")
		scheduledAt, scheduledFor := followUpTimestamps()

		requireErrorBody(t, scheduleFollowUpHTTP(t, "",
			followUpID, consultationID, patientID,
			formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
			"rest",
		), http.StatusGone, "patient_erased")
		expectStreamEventCount(t, "consultation", "follow_up", followUpID, 0)
		expectFollowUpRowCount(t, followUpID, 0)

		directFollowUpID := newID("fu-erased-guard-direct")
		err := testApp.CommandBus.Dispatch(ctx, &consultationpb.ScheduleFollowUp{
			FollowUpId:     directFollowUpID,
			ConsultationId: consultationID,
			PatientId:      patientID,
			ScheduledFor:   timestamppb.New(scheduledFor),
			Instructions:   "rest",
			ScheduledAt:    timestamppb.New(scheduledAt),
		})
		assertErrorIs(t, err, consultationpb.ErrPatientErased, encryption.ErrKeyDestroyed)
		assertErrorNotIs(t, err, consultationpb.ErrPatientNotFound)
		if !command.IsRejected(err) {
			t.Fatalf("erased patient schedule was not classified as command rejection: %v", err)
		}
		expectStreamEventCount(t, "consultation", "follow_up", directFollowUpID, 0)
		expectFollowUpRowCount(t, directFollowUpID, 0)
	})
}

func TestFollowUpPostErasureReadAndSnapshotLoad(t *testing.T) {
	ctx := context.Background()
	patientID := newID("fu-erase-read-patient")
	registerPatientOK(t, patientID, "Follow Up Erasure Read", "+1555"+newID("fu-phone"))
	consultationID := newID("consultation")
	followUpID := newID("follow-up")
	instructions := "secret follow up instructions 99"
	scheduledAt, scheduledFor := followUpTimestamps()

	expectStatus(t, scheduleFollowUpHTTP(t, "",
		followUpID, consultationID, patientID,
		formatFollowUpTime(scheduledFor), formatFollowUpTime(scheduledAt),
		instructions,
	), http.StatusCreated)

	extraEvents := []consultationv1.Event{
		consultationv1.FollowUpScheduled{
			FollowUpID:     followUpID,
			ConsultationID: consultationID,
			PatientID:      patientID,
			ScheduledFor:   scheduledFor,
			Instructions:   instructions,
			ScheduledAt:    scheduledAt,
		},
		consultationv1.FollowUpScheduled{
			FollowUpID:     followUpID,
			ConsultationID: consultationID,
			PatientID:      patientID,
			ScheduledFor:   scheduledFor,
			Instructions:   instructions,
			ScheduledAt:    scheduledAt,
		},
		consultationv1.FollowUpScheduled{
			FollowUpID:     followUpID,
			ConsultationID: consultationID,
			PatientID:      patientID,
			ScheduledFor:   scheduledFor,
			Instructions:   instructions,
			ScheduledAt:    scheduledAt,
		},
		consultationv1.FollowUpScheduled{
			FollowUpID:     followUpID,
			ConsultationID: consultationID,
			PatientID:      patientID,
			ScheduledFor:   scheduledFor,
			Instructions:   instructions,
			ScheduledAt:    scheduledAt,
		},
	}
	agg := newFollowUpTestAggregateStore(t, true)
	if err := agg.Write(ctx, followUpID, func(domain.FollowUp) ([]consultationv1.Event, error) {
		return extraEvents, nil
	}, consultationpersistence.WriteHooks[domain.FollowUp, consultationv1.Event]{}); err != nil {
		t.Fatalf("append follow-up events to trigger snapshot: %v", err)
	}

	if got := followUpSnapshotCount(t, followUpID); got != 1 {
		t.Fatalf("follow-up snapshot count after 5 events = %d, want 1", got)
	}
	var snapshotVersion int64
	var snapshotPayload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT stream_version, payload FROM consultation.snapshots
		WHERE stream_type = 'follow_up' AND stream_id = $1`, followUpID).Scan(&snapshotVersion, &snapshotPayload); err != nil {
		t.Fatalf("query follow-up snapshot: %v", err)
	}
	if snapshotVersion != 5 {
		t.Fatalf("follow-up snapshot version = %d, want 5", snapshotVersion)
	}
	if strings.Contains(string(snapshotPayload), instructions) {
		t.Fatal("follow-up snapshot leaked plaintext instructions")
	}

	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)

	view := getFollowUpJSON(t, followUpID)
	if view["instructions"] != "" || view["patient_erased"] != true {
		t.Fatalf("expected zero-redacted follow-up view after erasure, got %+v", view)
	}
	if view["follow_up_id"] != followUpID ||
		view["consultation_id"] != consultationID ||
		view["patient_id"] != patientID ||
		view["status"] != "scheduled" {
		t.Fatalf("post-erasure follow-up view lost non-PII fields: %+v", view)
	}

	persisted := loadPersistedEvents(t, "consultation", "follow_up", followUpID)
	if len(persisted) != 5 {
		t.Fatalf("persisted follow-up event count = %d, want 5", len(persisted))
	}
	if containsPlaintext(persisted, instructions) {
		t.Fatal("follow-up events leaked plaintext instructions")
	}
	decoded := decodeConsultationEvents(t, persisted)
	sawScheduled := 0
	for _, raw := range decoded {
		event, ok := raw.(consultationv1.FollowUpScheduled)
		if !ok {
			t.Fatalf("unexpected follow-up event type %T", raw)
		}
		sawScheduled++
		if event.Instructions != "" {
			t.Fatalf("replayed follow-up instructions leaked PII: %+v", event)
		}
		if event.FollowUpID != followUpID || event.ConsultationID != consultationID || event.PatientID != patientID {
			t.Fatalf("replayed follow-up metadata changed: %+v", event)
		}
		if !event.ScheduledFor.Equal(scheduledFor) || !event.ScheduledAt.Equal(scheduledAt) {
			t.Fatalf("replayed follow-up timestamps changed: %+v", event)
		}
	}
	if sawScheduled != 5 {
		t.Fatalf("replayed FollowUpScheduled count = %d, want 5", sawScheduled)
	}

	state, version, loadErr := agg.Load(ctx, followUpID)
	if loadErr != nil {
		t.Fatalf("post-erasure follow-up snapshot load failed: %v", loadErr)
	}
	if version != 5 {
		t.Fatalf("post-erasure follow-up loaded version = %d, want 5", version)
	}
	if !state.Scheduled || state.Cancelled || state.Status != domain.FollowUpStatusScheduled {
		t.Fatalf("post-erasure follow-up snapshot lost state flags: %+v", state)
	}
	if state.FollowUpID != followUpID || state.ConsultationID != consultationID || state.PatientID != patientID {
		t.Fatalf("post-erasure follow-up snapshot lost metadata: %+v", state)
	}
	if !state.ScheduledFor.Equal(scheduledFor) || !state.ScheduledAt.Equal(scheduledAt) {
		t.Fatalf("post-erasure follow-up snapshot lost timestamps: %+v", state)
	}
	if state.Instructions != "" {
		t.Fatalf("post-erasure follow-up snapshot instructions not zero-redacted: %q", state.Instructions)
	}
}

func TestFollowUpSnapshotTrigger(t *testing.T) {
	ctx := context.Background()
	patientID := newID("fu-snap-patient")
	registerPatientOK(t, patientID, "Follow Up Snapshot", "+1555"+newID("fu-phone"))
	consultationID := newID("consultation")
	followUpID := newID("follow-up-snapshot")
	instructions := "snapshot instructions secret 42"
	scheduledAt, scheduledFor := followUpTimestamps()
	agg := newFollowUpTestAggregateStore(t, false)

	buildEvents := func(count int, startOffset time.Duration) []consultationv1.Event {
		events := make([]consultationv1.Event, 0, count)
		for i := range count {
			offset := time.Duration(i) * time.Hour
			events = append(events, consultationv1.FollowUpScheduled{
				FollowUpID:     followUpID,
				ConsultationID: consultationID,
				PatientID:      patientID,
				ScheduledFor:   scheduledFor.Add(startOffset + offset),
				Instructions:   instructions,
				ScheduledAt:    scheduledAt.Add(time.Duration(i) * time.Minute),
			})
		}
		return events
	}

	if err := agg.Write(ctx, followUpID, func(domain.FollowUp) ([]consultationv1.Event, error) {
		return buildEvents(4, 0), nil
	}, consultationpersistence.WriteHooks[domain.FollowUp, consultationv1.Event]{}); err != nil {
		t.Fatalf("append 4 follow-up events: %v", err)
	}
	if got := followUpSnapshotCount(t, followUpID); got != 0 {
		t.Fatalf("follow-up snapshot count after 4 events = %d, want 0", got)
	}
	expectStreamEventCount(t, "consultation", "follow_up", followUpID, 4)

	lastEvents := buildEvents(1, 4*time.Hour)
	if err := agg.Write(ctx, followUpID, func(domain.FollowUp) ([]consultationv1.Event, error) {
		return lastEvents, nil
	}, consultationpersistence.WriteHooks[domain.FollowUp, consultationv1.Event]{}); err != nil {
		t.Fatalf("append 5th follow-up event: %v", err)
	}
	if got := followUpSnapshotCount(t, followUpID); got != 1 {
		t.Fatalf("follow-up snapshot count after 5 events = %d, want 1", got)
	}
	expectStreamEventCount(t, "consultation", "follow_up", followUpID, 5)

	var snapshotVersion int64
	var snapshotPayload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT stream_version, payload FROM consultation.snapshots
		WHERE stream_type = 'follow_up' AND stream_id = $1`, followUpID).Scan(&snapshotVersion, &snapshotPayload); err != nil {
		t.Fatalf("query follow-up snapshot: %v", err)
	}
	if snapshotVersion != 5 {
		t.Fatalf("follow-up snapshot version = %d, want 5", snapshotVersion)
	}
	if strings.Contains(string(snapshotPayload), instructions) {
		t.Fatal("follow-up snapshot leaked plaintext instructions")
	}

	state, version, loadErr := agg.Load(ctx, followUpID)
	if loadErr != nil {
		t.Fatalf("load follow-up snapshot: %v", loadErr)
	}
	if version != 5 {
		t.Fatalf("loaded follow-up version = %d, want 5", version)
	}
	last := lastEvents[0].(consultationv1.FollowUpScheduled)
	if state.Instructions != instructions || !state.ScheduledFor.Equal(last.ScheduledFor) || !state.ScheduledAt.Equal(last.ScheduledAt) {
		t.Fatalf("loaded follow-up snapshot state = %+v, want instructions and last event timestamps", state)
	}
}

func TestFollowUpEndpointsAuth(t *testing.T) {
	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/v1/follow-ups", body: "{}"},
		{method: http.MethodPost, path: "/v1/follow-ups/some-id/cancel", body: "{}"},
		{method: http.MethodGet, path: "/v1/follow-ups/some-id"},
	}
	receptionist := "Bearer " + bearerToken(t, rest.RoleReceptionist)
	privacyOfficer := "Bearer " + bearerToken(t, rest.RolePrivacyOfficer)
	for _, endpoint := range endpoints {
		requireErrorBody(t, rawAPI(t, testServer.URL, endpoint.method, endpoint.path, "", "", endpoint.body), http.StatusUnauthorized, "unauthorized")
		requireErrorBody(t, rawAPI(t, testServer.URL, endpoint.method, endpoint.path, receptionist, "", endpoint.body), http.StatusForbidden, "forbidden")
		requireErrorBody(t, rawAPI(t, testServer.URL, endpoint.method, endpoint.path, privacyOfficer, "", endpoint.body), http.StatusForbidden, "forbidden")
	}
}
