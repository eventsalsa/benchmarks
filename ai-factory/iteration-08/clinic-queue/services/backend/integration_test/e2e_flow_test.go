//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"uuid"

	consultationmessaging "clinic-queue/backend/internal/component/consultation/infra/messaging"
	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"
	"google.golang.org/protobuf/proto"

	publicevents "clinic-queue/backend/internal/component/reception/public/events"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func TestEndToEndReceptionToConsultationWithSealedPayload(t *testing.T) {
	rt := newTestRuntime(t)
	patientID := "pat-" + uuid.New().String()
	queueEntryID := "qe-" + uuid.New().String()
	consultationID := queueEntryID
	displayName := "Ada Lovelace"

	rt.mustRequest(context.Background(), http.MethodPost, "/patients", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"full_name":%q,"contact_info":"ada@example.com"}`, patientID, displayName),
		http.StatusNoContent)
	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/check-in", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"display_name":%q,"reason":"Fever"}`, patientID, displayName),
		http.StatusNoContent)

	var patientNameCipher string
	if err := rt.pool.QueryRow(
		context.Background(),
		`SELECT full_name_cipher FROM reception.patients WHERE patient_id = $1`,
		patientID,
	).Scan(&patientNameCipher); err != nil {
		t.Fatalf("query patient ciphertext: %v", err)
	}
	if patientNameCipher == "" || strings.Contains(patientNameCipher, displayName) || !strings.HasPrefix(patientNameCipher, "v1:") {
		t.Fatalf("patient name was not encrypted at rest: %q", patientNameCipher)
	}

	rt.mustRequest(context.Background(), http.MethodPost, "/queue-entries/"+queueEntryID+"/call", tokenReceptionist,
		fmt.Sprintf(`{"patient_id":%q,"room":"Room 1","display_name":%q}`, patientID, displayName),
		http.StatusNoContent)

	rt.waitFor("PatientCalledV1 published to Watermill", func() (bool, error) {
		return lastCapturedMessage(rt, publicevents.TopicPatientCalledV1) != nil, nil
	})
	called := lastCapturedMessage(rt, publicevents.TopicPatientCalledV1)
	if called == nil {
		t.Fatal("PatientCalledV1 was not published to Watermill")
	}
	if got := called.Metadata.Get(cqrsmessaging.MetaEncryption); got != string(cqrsmessaging.EncryptionNone) {
		t.Fatalf("outer MetaEncryption = %q, want %q", got, cqrsmessaging.EncryptionNone)
	}
	outer, err := consultationmessaging.ParseOuterMetadata(called.Metadata)
	if err != nil {
		t.Fatalf("parse outer metadata: %v", err)
	}
	if outer.Type != publicevents.ContractTypePatientCalledV1 || outer.BC != publicevents.ProducerBC {
		t.Fatalf("unexpected outer contract metadata: %+v", outer)
	}

	var contract publicevents.PatientCalledV1
	if err := proto.Unmarshal(called.Payload, &contract); err != nil {
		t.Fatalf("unmarshal PatientCalledV1: %v", err)
	}
	if contract.EventId == "" || contract.EventId != outer.EventID {
		t.Fatalf("event id mismatch: contract=%q metadata=%q", contract.EventId, outer.EventID)
	}
	if contract.QueueEntryId != queueEntryID || contract.PatientId != patientID || contract.Room != "Room 1" {
		t.Fatalf("unexpected routing fields: queue_entry=%q patient=%q room=%q", contract.QueueEntryId, contract.PatientId, contract.Room)
	}
	if contract.CalledAt == nil || !contract.CalledAt.IsValid() {
		t.Fatal("PatientCalledV1 missing called_at")
	}
	sealed := contract.SealedPayload
	if sealed == nil {
		t.Fatal("PatientCalledV1 missing sealed_payload")
	}
	if sealed.Algorithm != publicevents.SealedPayloadAlgorithmAES256GCM {
		t.Fatalf("sealed payload algorithm = %q", sealed.Algorithm)
	}
	if sealed.KekId != testTransitKEKID || len(sealed.WrappedDek) == 0 || len(sealed.Ciphertext) == 0 {
		t.Fatalf("unexpected sealed payload fields: kek=%q wrapped=%d cipher=%d", sealed.KekId, len(sealed.WrappedDek), len(sealed.Ciphertext))
	}
	assertSealedPayloadFields(t, sealed)

	aad, err := consultationmessaging.BuildReceptionAAD(contract.EventId, publicevents.ContractTypePatientCalledV1)
	if err != nil {
		t.Fatalf("build receiver AAD: %v", err)
	}
	plaintext, err := rt.crypto.transitEnvelope.Open(context.Background(), envelope.SealedBlob{
		KEKID:      sealed.KekId,
		WrappedDEK: sealed.WrappedDek,
		Ciphertext: sealed.Ciphertext,
	}, aad)
	if err != nil {
		t.Fatalf("open sealed payload: %v", err)
	}
	var payload publicevents.PatientCalledPayloadV1
	if err := proto.Unmarshal(plaintext, &payload); err != nil {
		t.Fatalf("unmarshal sealed payload: %v", err)
	}
	if payload.DisplayName != displayName {
		t.Fatalf("sealed display name = %q, want %q", payload.DisplayName, displayName)
	}

	rt.waitFor("consultation projection created by PatientCalledV1 subscriber", func() (bool, error) {
		rec := rt.request(context.Background(), http.MethodGet, "/consultations/"+consultationID, tokenClinician, "")
		switch rec.Code {
		case http.StatusOK:
			return true, nil
		case http.StatusNotFound:
			return false, nil
		default:
			return false, fmt.Errorf("unexpected status %d: %s", rec.Code, rec.Body.String())
		}
	})

	summary := getConsultationSummary(t, rt, consultationID)
	if summary.PatientID != patientID || summary.Room != "Room 1" || summary.PatientDisplayName != displayName {
		t.Fatalf("unexpected consultation summary: %+v", summary)
	}
	if summary.Completed || summary.Erased {
		t.Fatalf("consultation should be active: %+v", summary)
	}

	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/notes", tokenClinician,
		fmt.Sprintf(`{"patient_id":%q,"note_text":"Stable vitals"}`, patientID),
		http.StatusNoContent)
	summary = getConsultationSummary(t, rt, consultationID)
	if len(summary.Notes) != 1 || summary.Notes[0] != "Stable vitals" {
		t.Fatalf("unexpected notes: %+v", summary.Notes)
	}

	rt.mustRequest(context.Background(), http.MethodPost, "/consultations/"+consultationID+"/complete", tokenClinician,
		"", http.StatusNoContent)
	summary = getConsultationSummary(t, rt, consultationID)
	if !summary.Completed {
		t.Fatalf("consultation not marked completed: %+v", summary)
	}

	var notesCipherRaw []byte
	if err := rt.pool.QueryRow(
		context.Background(),
		`SELECT notes_cipher FROM consultation.consultations WHERE consultation_id = $1`,
		consultationID,
	).Scan(&notesCipherRaw); err != nil {
		t.Fatalf("query notes ciphertext: %v", err)
	}
	if strings.Contains(string(notesCipherRaw), "Stable vitals") {
		t.Fatalf("clinical note was stored in plaintext: %s", notesCipherRaw)
	}
}

func assertSealedPayloadFields(t *testing.T, sealed *publicevents.SealedPayload) {
	t.Helper()
	fields := sealed.ProtoReflect().Descriptor().Fields()
	if fields.Len() != 4 {
		t.Fatalf("SealedPayload must have exactly 4 fields, got %d", fields.Len())
	}
	got := make(map[string]bool, fields.Len())
	for i := 0; i < fields.Len(); i++ {
		got[string(fields.Get(i).Name())] = true
	}
	for _, name := range []string{"algorithm", "kek_id", "wrapped_dek", "ciphertext"} {
		if !got[name] {
			t.Fatalf("SealedPayload missing field %q", name)
		}
	}
	for _, forbidden := range []string{"nonce", "aad"} {
		if got[forbidden] {
			t.Fatalf("SealedPayload must not contain %q", forbidden)
		}
	}
}

func lastCapturedMessage(rt *testRuntime, topic string) *capturedMessage {
	messages := rt.publisher.Messages()
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Topic == topic {
			message := messages[i]
			return &message
		}
	}
	return nil
}

func getConsultationSummary(t *testing.T, rt *testRuntime, consultationID string) ogenapi.ConsultationSummary {
	t.Helper()
	rec := rt.mustRequest(context.Background(), http.MethodGet, "/consultations/"+consultationID, tokenClinician, "", http.StatusOK)
	var summary ogenapi.ConsultationSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode consultation summary: %v; body=%s", err, rec.Body.String())
	}
	return summary
}
