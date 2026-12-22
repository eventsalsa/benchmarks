//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"eventsalsa.dev/encryption"
	"google.golang.org/protobuf/proto"

	consultationevents "clinic-queue/backend/internal/component/consultation/domain/events/v1"
	consultationmessaging "clinic-queue/backend/internal/component/consultation/infra/messaging"
	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	receptionevents "clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
)

func TestErasePatientCryptoShredsReceptionAndFansOutToConsultation(t *testing.T) {
	rt := newTestRuntime(t)
	patientID := "pat-" + uuid.New().String()
	queueEntryID := "qe-" + uuid.New().String()
	consultationID := queueEntryID
	ctx := context.Background()

	rt.mustRequest(ctx, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Erase Target","contact_info":"erase.target@example.com"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Erase Target","reason":"Sensitive reason"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 1","display_name":"Erase Target"}`, patientID),
		http.StatusNoContent)
	rt.waitFor("consultation started by PatientCalledV1", func() (bool, error) {
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.consultations WHERE consultation_id = $1 AND patient_id = $2`,
			consultationID, patientID,
		) == 1, nil
	})
	rt.mustRequest(ctx, http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician,
		fmt.Sprintf(`{"patient_id":%q,"note_text":"Sensitive clinical note"}`, patientID),
		http.StatusNoContent)

	if got := rt.queryInt(`SELECT COUNT(*) FROM reception.patient_blind_index WHERE patient_id = $1 AND contact_bidx IS NOT NULL`, patientID); got != 1 {
		t.Fatalf("blind index not populated before erasure")
	}
	if got := rt.queryInt(`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'patient' AND stream_id = $1`, patientID); got != 1 {
		t.Fatalf("patient snapshot count before erasure = %d, want 1", got)
	}
	if got := rt.queryInt(`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'queue_entry' AND stream_id = $1`, queueEntryID); got != 1 {
		t.Fatalf("queue entry snapshot count before erasure = %d, want 1", got)
	}
	if got := rt.queryInt(`SELECT COUNT(*) FROM consultation.snapshots WHERE stream_type = 'consultation' AND stream_id = $1`, consultationID); got != 1 {
		t.Fatalf("consultation snapshot count before erasure = %d, want 1", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		receptionpersistence.PatientKeyScope, patientID,
	); got != 1 {
		t.Fatalf("reception patient key row count before erasure = %d, want 1", got)
	}

	rt.mustRequest(ctx, http.MethodDelete, "/patients/"+patientID, tokenAdmin, "", http.StatusNoContent)

	destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.PatientKeyScope, patientID)
	if err != nil {
		t.Fatalf("IsDestroyed reception patient key: %v", err)
	}
	if !destroyed {
		t.Fatal("reception patient key tombstone missing after ErasePatient")
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = $1 AND scope_id = $2`,
		receptionpersistence.PatientKeyScope, patientID,
	); got != 1 {
		t.Fatalf("reception tombstone row count = %d, want 1", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		receptionpersistence.PatientKeyScope, patientID,
	); got != 0 {
		t.Fatalf("reception key rows remaining after erasure = %d, want 0", got)
	}

	rt.waitFor("consultation erasure fan-out", func() (bool, error) {
		destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, consultationpersistence.PatientKeyScope, patientID)
		if err != nil {
			return false, err
		}
		if !destroyed {
			return false, nil
		}
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.events WHERE stream_type = 'consultation' AND stream_id = $1 AND event_type = 'PatientRecordsErased'`,
			"erasure:"+patientID,
		) == 1, nil
	})

	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		consultationpersistence.PatientKeyScope, patientID,
	); got != 0 {
		t.Fatalf("consultation key rows remaining after fan-out = %d, want 0", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'patient' AND stream_id = $1`,
		patientID,
	); got != 0 {
		t.Fatalf("patient snapshot count after erasure = %d, want 0", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'queue_entry' AND stream_id = $1`,
		queueEntryID,
	); got != 0 {
		t.Fatalf("queue entry snapshot count after erasure = %d, want 0", got)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM consultation.snapshots WHERE stream_type = 'consultation' AND stream_id = $1`,
		consultationID,
	); got != 0 {
		t.Fatalf("consultation snapshot count after fan-out = %d, want 0", got)
	}

	if got := rt.queryInt(`
		SELECT COUNT(*) FROM reception.patients
		WHERE patient_id = $1 AND erased = TRUE
		  AND full_name_cipher = '' AND contact_info_cipher = ''`, patientID); got != 1 {
		t.Fatalf("patient read model was not scrubbed")
	}
	if got := rt.queryInt(`
		SELECT COUNT(*) FROM reception.patient_blind_index
		WHERE patient_id = $1 AND contact_bidx IS NULL`, patientID); got != 1 {
		t.Fatalf("blind index was not scrubbed to NULL")
	}
	if got := rt.queryInt(`
		SELECT COUNT(*) FROM reception.queue_entries
		WHERE queue_entry_id = $1 AND display_name_cipher = '' AND reason_cipher = ''
		  AND room = '' AND status = 'erased'`, queueEntryID); got != 1 {
		t.Fatalf("queue entry read model was not scrubbed")
	}
	if got := rt.queryInt(`
		SELECT COUNT(*) FROM consultation.consultations
		WHERE consultation_id = $1 AND erased = TRUE
		  AND patient_display_name_cipher = '' AND notes_cipher = '[]'::jsonb`, consultationID); got != 1 {
		t.Fatalf("consultation read model was not scrubbed")
	}

	erasedMessage := lastCapturedMessage(rt, publicevents.TopicPatientErasedV1)
	if erasedMessage == nil {
		t.Fatal("PatientErasedV1 was not published")
	}
	if got := erasedMessage.Metadata.Get(cqrsmessaging.MetaEncryption); got != string(cqrsmessaging.EncryptionNone) {
		t.Fatalf("PatientErasedV1 outer encryption = %q, want none", got)
	}
	if _, err := consultationmessaging.ParseOuterMetadata(erasedMessage.Metadata); err != nil {
		t.Fatalf("parse PatientErasedV1 outer metadata: %v", err)
	}
	var erasedContract publicevents.PatientErasedV1
	if err := proto.Unmarshal(erasedMessage.Payload, &erasedContract); err != nil {
		t.Fatalf("unmarshal PatientErasedV1: %v", err)
	}
	if erasedContract.PatientId != patientID || erasedContract.EventId == "" || erasedContract.ErasedAt == nil {
		t.Fatalf("unexpected PatientErasedV1 contract: event=%q patient=%q", erasedContract.EventId, erasedContract.PatientId)
	}
	if fields := erasedContract.ProtoReflect().Descriptor().Fields(); fields.Len() != 3 {
		t.Fatalf("PatientErasedV1 must stay minimal (3 fields), got %d", fields.Len())
	}

	assertReceptionEventsZeroRedacted(t, rt, "patient", patientID, true)
	assertReceptionEventsZeroRedacted(t, rt, "queue_entry", queueEntryID, false)
	assertConsultationEventsZeroRedacted(t, rt, consultationID)

	for _, scope := range []string{
		receptionpersistence.PatientKeyScope,
		consultationpersistence.PatientKeyScope,
	} {
		if _, err := rt.crypto.keyStore.CreateKey(ctx, rt.pool, scope, patientID); !errors.Is(err, encryption.ErrKeyDestroyed) {
			t.Fatalf("CreateKey after DestroyKeys for %s: got %v, want ErrKeyDestroyed", scope, err)
		}
	}

	assertGoneResponse(t, rt.request(ctx, http.MethodGet, "/patients/"+patientID, tokenReceptionist, ""))
	assertGoneResponse(t, rt.request(ctx, http.MethodGet, "/consultations/"+consultationID, tokenClinician, ""))
	assertGoneResponse(t, rt.request(ctx, http.MethodPatch, "/patients/"+patientID+"/contact", tokenReceptionist, `{"contact_info":"new@example.com"}`))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Erase Target"}`, patientID)))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/consultations", tokenClinician,
		fmt.Sprintf(`{"consultation_id":"cons-after-%s","patient_id":%q,"room":"Room 1","patient_display_name":"Erase Target"}`, uuid.New().String(), patientID)))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician,
		fmt.Sprintf(`{"patient_id":%q,"note_text":"after erasure"}`, patientID)))
}

func TestPostErasureQueueAndConsultationWritesReturnGone(t *testing.T) {
	rt := newTestRuntime(t)
	patientID := "pat-" + uuid.New().String()
	queueEntryID := "qe-" + uuid.New().String()
	consultationID := queueEntryID
	ctx := context.Background()

	rt.mustRequest(ctx, http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":"Post Erase Target","contact_info":"post.erase@example.com"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":"Post Erase Target","reason":"Sensitive reason"}`, patientID),
		http.StatusNoContent)
	rt.mustRequest(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 7","display_name":"Post Erase Target"}`, patientID),
		http.StatusNoContent)
	rt.waitFor("consultation started by PatientCalledV1", func() (bool, error) {
		return rt.queryInt(
			`SELECT COUNT(*) FROM consultation.consultations WHERE consultation_id = $1 AND patient_id = $2`,
			consultationID, patientID,
		) == 1, nil
	})

	rt.mustRequest(ctx, http.MethodDelete, "/patients/"+patientID, tokenAdmin, "", http.StatusNoContent)
	rt.waitFor("consultation erasure fan-out", func() (bool, error) {
		destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, consultationpersistence.PatientKeyScope, patientID)
		if err != nil {
			return false, err
		}
		return destroyed, nil
	})

	if got := rt.queryInt(`
		SELECT COUNT(*) FROM reception.queue_entries
		WHERE queue_entry_id = $1 AND patient_id = $2
		  AND display_name_cipher = '' AND reason_cipher = '' AND room = '' AND status = 'erased'`,
		queueEntryID, patientID); got != 1 {
		t.Fatalf("queue entry was not redacted after erasure")
	}

	otherPatientID := "pat-" + uuid.New().String()
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 8","display_name":"Other"}`, otherPatientID)))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 8","display_name":"Post Erase Target"}`, patientID)))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/cancel", tokenReceptionist, ""))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/queue-entries/"+queueEntryID+"/no-show", tokenReceptionist, ""))
	assertGoneResponse(t, rt.request(ctx, http.MethodPost, "/consultations/"+consultationID+"/complete", tokenClinician, ""))
}

func assertReceptionEventsZeroRedacted(
	t *testing.T,
	rt *testRuntime,
	streamType, streamID string,
	includePatientRegistered bool,
) {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin replay tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stream, err := rt.receptionEventStore.ReadStream(ctx, tx, streamType, streamID, nil, nil)
	if err != nil {
		t.Fatalf("read %s stream: %v", streamType, err)
	}
	events, err := rt.receptionEventCodec.Decode(ctx, tx, stream.Events)
	if err != nil {
		t.Fatalf("decode %s stream: %v", streamType, err)
	}
	if len(events) == 0 {
		t.Fatalf("expected persisted events for %s/%s", streamType, streamID)
	}
	for _, event := range events {
		switch ev := event.(type) {
		case receptionevents.PatientRegistered:
			if includePatientRegistered && (ev.FullName != "" || ev.ContactInfo != "") {
				t.Fatalf("replayed PatientRegistered leaked PII: %+v", ev)
			}
		case receptionevents.PatientContactUpdated:
			if includePatientRegistered && ev.ContactInfo != "" {
				t.Fatalf("replayed PatientContactUpdated leaked PII: %+v", ev)
			}
		case receptionevents.PatientCheckedIn:
			if ev.DisplayName != "" || ev.Reason != "" {
				t.Fatalf("replayed PatientCheckedIn leaked PII: %+v", ev)
			}
		case receptionevents.PatientCalled:
			if ev.DisplayName != "" {
				t.Fatalf("replayed PatientCalled leaked PII: %+v", ev)
			}
		}
	}
}

func assertConsultationEventsZeroRedacted(t *testing.T, rt *testRuntime, consultationID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin replay tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stream, err := rt.consultationEventStore.ReadStream(ctx, tx, "consultation", consultationID, nil, nil)
	if err != nil {
		t.Fatalf("read consultation stream: %v", err)
	}
	events, err := rt.consultationEventCodec.Decode(ctx, tx, stream.Events)
	if err != nil {
		t.Fatalf("decode consultation stream: %v", err)
	}
	if len(events) == 0 {
		t.Fatalf("expected persisted consultation events for %s", consultationID)
	}
	for _, event := range events {
		switch ev := event.(type) {
		case consultationevents.ConsultationStarted:
			if ev.PatientDisplayName != "" {
				t.Fatalf("replayed ConsultationStarted leaked PII: %+v", ev)
			}
		case consultationevents.ClinicalNoteRecorded:
			if ev.NoteText != "" {
				t.Fatalf("replayed ClinicalNoteRecorded leaked PII: %+v", ev)
			}
		}
	}
}

func assertGoneResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusGone {
		t.Fatalf("status = %d, want 410; body=%s", rec.Code, rec.Body.String())
	}
	var decoded ogenapi.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode error response: %v; body=%s", err, rec.Body.String())
	}
	if decoded.Code != "gone" {
		t.Fatalf("error code = %q, want gone; body=%s", decoded.Code, rec.Body.String())
	}
}
