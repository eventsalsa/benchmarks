//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/hash"

	consultationv1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
	consultationpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	receptionv1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	receptionpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/delivery/http/rest"
)

func TestPatientErasureSnapshotsAndReplay(t *testing.T) {
	ctx := context.Background()
	patientID := newID("life-patient")
	secretName := "Erasure Secret Patient Name"
	phones := []string{
		"+1555100001",
		"+1555100002",
		"+1555100003",
		"+1555100004",
		"+1555100005",
	}
	registerPatientOK(t, patientID, secretName, phones[0])
	for _, phone := range phones[1:] {
		expectStatus(t, updateContact(t, "", patientID, phone), http.StatusNoContent)
	}

	var snapshotCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM reception.snapshots
		WHERE stream_type = 'patient' AND stream_id = $1`, patientID).Scan(&snapshotCount); err != nil {
		t.Fatalf("query patient snapshot count: %v", err)
	}
	if snapshotCount != 1 {
		t.Fatalf("patient snapshot count after 5 events = %d, want 1", snapshotCount)
	}
	var snapshotVersion int64
	var snapshotPayload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT stream_version, payload FROM reception.snapshots
		WHERE stream_type = 'patient' AND stream_id = $1`, patientID).Scan(&snapshotVersion, &snapshotPayload); err != nil {
		t.Fatalf("query patient snapshot: %v", err)
	}
	if snapshotVersion != 5 {
		t.Fatalf("patient snapshot version = %d, want 5", snapshotVersion)
	}
	for _, secret := range append([]string{secretName}, phones...) {
		if strings.Contains(string(snapshotPayload), secret) {
			t.Fatalf("patient snapshot payload leaked plaintext %q", secret)
		}
	}

	blindIndex := hash.NewHMACHasher(testConfig.PhoneBlindIndexSecret).Hash(strings.ToLower(strings.TrimSpace(phones[len(phones)-1])))
	var storedBlindIndex string
	if err := testPool.QueryRow(ctx, `
		SELECT COALESCE(phone_bidx, '') FROM reception.patient_directory
		WHERE patient_id = $1`, patientID).Scan(&storedBlindIndex); err != nil {
		t.Fatalf("query patient blind index: %v", err)
	}
	if storedBlindIndex != blindIndex {
		t.Fatalf("phone_bidx = %q, want canonical HMAC %q", storedBlindIndex, blindIndex)
	}

	entryID := newID("life-entry")
	visitReason := "visit reason secret 42"
	checkInOK(t, entryID, patientID, "urgent", visitReason)

	patientEvents := loadPersistedEvents(t, "reception", "patient", patientID)
	if containsPlaintext(patientEvents, append([]string{secretName}, phones...)...) {
		t.Fatal("reception patient events leaked plaintext PII")
	}
	entryEvents := loadPersistedEvents(t, "reception", "queue_entry", entryID)
	if containsPlaintext(entryEvents, visitReason) {
		t.Fatal("reception queue events leaked plaintext visit reason")
	}

	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)

	var (
		fullName      string
		contactPhone  string
		phoneBidxNull bool
		erased        bool
		erasedAt      string
	)
	if err := testPool.QueryRow(ctx, `
		SELECT full_name, contact_phone, phone_bidx IS NULL, erased, erased_at
		FROM reception.patient_directory
		WHERE patient_id = $1`, patientID).Scan(&fullName, &contactPhone, &phoneBidxNull, &erased, &erasedAt); err != nil {
		t.Fatalf("query erased patient directory: %v", err)
	}
	if fullName != "" || contactPhone != "" || !phoneBidxNull || !erased || erasedAt == "" {
		t.Fatalf("unexpected erased directory row: name=%q phone=%q bidxNull=%v erased=%v erasedAt=%q",
			fullName, contactPhone, phoneBidxNull, erased, erasedAt)
	}
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM reception.snapshots
		WHERE stream_type = 'patient' AND stream_id = $1`, patientID).Scan(&snapshotCount); err != nil {
		t.Fatalf("query snapshot count after erase: %v", err)
	}
	if snapshotCount != 0 {
		t.Fatalf("patient snapshot count after erase = %d, want 0", snapshotCount)
	}
	var keyCount, tombstoneCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys
		WHERE scope = 'patient' AND scope_id = $1`, patientID).Scan(&keyCount); err != nil {
		t.Fatalf("query patient keys: %v", err)
	}
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones
		WHERE scope = 'patient' AND scope_id = $1`, patientID).Scan(&tombstoneCount); err != nil {
		t.Fatalf("query patient tombstones: %v", err)
	}
	if keyCount != 0 || tombstoneCount != 1 {
		t.Fatalf("patient key rows = %d, tombstones = %d, want 0 and 1", keyCount, tombstoneCount)
	}

	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
	var erasedEventCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM reception.events
		WHERE stream_type = 'patient' AND stream_id = $1 AND event_type = 'PatientErased'`,
		patientID).Scan(&erasedEventCount); err != nil {
		t.Fatalf("query erased event count: %v", err)
	}
	if erasedEventCount != 1 {
		t.Fatalf("PatientErased event count after duplicate erase = %d, want 1", erasedEventCount)
	}

	decodedPatient := decodeReceptionEvents(t, loadPersistedEvents(t, "reception", "patient", patientID))
	var sawRegistered, sawUpdated, sawErased bool
	for _, raw := range decodedPatient {
		switch event := raw.(type) {
		case receptionv1.PatientRegistered:
			sawRegistered = true
			if event.FullName != "" || event.ContactPhone != "" {
				t.Fatalf("replayed PatientRegistered leaked PII: %+v", event)
			}
		case receptionv1.PatientContactUpdated:
			sawUpdated = true
			if event.ContactPhone != "" {
				t.Fatalf("replayed PatientContactUpdated leaked phone: %+v", event)
			}
		case receptionv1.PatientErased:
			sawErased = true
		}
	}
	if !sawRegistered || !sawUpdated || !sawErased {
		t.Fatalf("replay missing events: registered=%v updated=%v erased=%v", sawRegistered, sawUpdated, sawErased)
	}

	decodedEntry := decodeReceptionEvents(t, loadPersistedEvents(t, "reception", "queue_entry", entryID))
	var sawCheckedIn bool
	for _, raw := range decodedEntry {
		if event, ok := raw.(receptionv1.PatientCheckedIn); ok {
			sawCheckedIn = true
			if event.VisitReason != "" {
				t.Fatalf("replayed PatientCheckedIn leaked visit reason: %+v", event)
			}
		}
	}
	if !sawCheckedIn {
		t.Fatal("replay missing PatientCheckedIn event")
	}
}

func TestConsultationSnapshotsRedactionAndReplay(t *testing.T) {
	ctx := context.Background()
	patientID, _, consultationID := setupOpenedConsultation(t, "life-consult")
	billingSecret := "billing-secret-value-77"
	noteOne := "note secret one"
	noteTwo := "note secret two"

	expectStatus(t, startConsultation(t, "", consultationID, "clinician-9", billingSecret), http.StatusNoContent)
	expectStatus(t, recordClinicalNote(t, "", consultationID, "note-1", noteOne), http.StatusNoContent)
	expectStatus(t, recordClinicalNote(t, "", consultationID, "note-2", noteTwo), http.StatusNoContent)
	expectStatus(t, completeConsultation(t, "", consultationID, "recovered"), http.StatusNoContent)

	var snapshotCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM consultation.snapshots
		WHERE stream_type = 'consultation' AND stream_id = $1`, consultationID).Scan(&snapshotCount); err != nil {
		t.Fatalf("query consultation snapshot count: %v", err)
	}
	if snapshotCount != 1 {
		t.Fatalf("consultation snapshot count after 5 events = %d, want 1", snapshotCount)
	}
	var snapshotVersion int64
	var snapshotPayload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT stream_version, payload FROM consultation.snapshots
		WHERE stream_type = 'consultation' AND stream_id = $1`, consultationID).Scan(&snapshotVersion, &snapshotPayload); err != nil {
		t.Fatalf("query consultation snapshot: %v", err)
	}
	if snapshotVersion != 5 {
		t.Fatalf("consultation snapshot version = %d, want 5", snapshotVersion)
	}
	for _, secret := range []string{billingSecret, noteOne, noteTwo} {
		if strings.Contains(string(snapshotPayload), secret) {
			t.Fatalf("consultation snapshot payload leaked plaintext %q", secret)
		}
	}

	consultationEvents := loadPersistedEvents(t, "consultation", "consultation", consultationID)
	if containsPlaintext(consultationEvents, billingSecret, noteOne, noteTwo) {
		t.Fatal("consultation events leaked plaintext billing reference or note text")
	}

	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
	waitForSummaryRedacted(t, consultationID)

	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM consultation.snapshots
		WHERE stream_type = 'consultation' AND stream_id = $1`, consultationID).Scan(&snapshotCount); err != nil {
		t.Fatalf("query consultation snapshot count after erase: %v", err)
	}
	if snapshotCount != 0 {
		t.Fatalf("consultation snapshot count after erase = %d, want 0", snapshotCount)
	}

	var (
		status        string
		redacted      bool
		billingCipher string
		erasedAt      string
	)
	if err := testPool.QueryRow(ctx, `
		SELECT status, redacted, billing_ref_ciphertext, erased_at
		FROM consultation.consultation_summaries
		WHERE consultation_id = $1`, consultationID).Scan(&status, &redacted, &billingCipher, &erasedAt); err != nil {
		t.Fatalf("query consultation summary: %v", err)
	}
	if !redacted || status != "redacted" || billingCipher != "" || erasedAt == "" {
		t.Fatalf("unexpected redacted summary: status=%q redacted=%v billing=%q erasedAt=%q",
			status, redacted, billingCipher, erasedAt)
	}

	var activeConsultationKeys int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM infrastructure.encryption_keys
		WHERE scope = 'consultation' AND scope_id = $1 AND revoked_at IS NULL`,
		consultationID).Scan(&activeConsultationKeys); err != nil {
		t.Fatalf("query consultation keys: %v", err)
	}
	if activeConsultationKeys != 1 {
		t.Fatalf("active consultation keys = %d, want 1", activeConsultationKeys)
	}

	decoded := decodeConsultationEvents(t, loadPersistedEvents(t, "consultation", "consultation", consultationID))
	var (
		sawStarted bool
		sawErased  bool
		noteCount  int
	)
	for _, raw := range decoded {
		switch event := raw.(type) {
		case consultationv1.ConsultationStarted:
			sawStarted = true
			if event.BillingRef != billingSecret {
				t.Fatalf("replayed billing_ref = %q, want %q", event.BillingRef, billingSecret)
			}
		case consultationv1.ClinicalNoteRecorded:
			noteCount++
			if event.NoteText != "" {
				t.Fatalf("replayed note text leaked PII: %+v", event)
			}
		case consultationv1.ConsultationPatientErased:
			sawErased = true
		}
	}
	if !sawStarted || !sawErased || noteCount != 2 {
		t.Fatalf("replay missing events: started=%v erased=%v notes=%d", sawStarted, sawErased, noteCount)
	}
}

func TestPostErasureErrorsAndUnknownProbes(t *testing.T) {
	ctx := context.Background()
	patientID, _, consultationID := setupOpenedConsultation(t, "post-erase")
	expectStatus(t, startConsultation(t, "", consultationID, "clinician-1", "bill-post-erase"), http.StatusNoContent)
	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)
	waitForSummaryRedacted(t, consultationID)

	requireErrorBody(t, updateContact(t, "", patientID, "+15550001"), http.StatusGone, "patient_erased")
	requireErrorBody(t, checkInPatient(t, "", newID("post-entry"), patientID, "standard", "x"), http.StatusGone, "patient_erased")
	requireErrorBody(t, recordClinicalNote(t, "", consultationID, "note-post", "text"), http.StatusGone, "patient_erased")
	requireErrorBody(t, startConsultation(t, "", consultationID, "clinician-2", "bill-post-erasure"), http.StatusGone, "consultation_redacted")
	requireErrorBody(t, completeConsultation(t, "", consultationID, "recovered"), http.StatusGone, "consultation_redacted")

	expectStreamEventCount(t, "consultation", "consultation", consultationID, 3)
	var snapshotCount int
	if err := testPool.QueryRow(ctx, `
		SELECT COUNT(*) FROM consultation.snapshots
		WHERE stream_type = 'consultation' AND stream_id = $1`, consultationID).Scan(&snapshotCount); err != nil {
		t.Fatalf("query consultation snapshot count after rejected post-erasure writes: %v", err)
	}
	if snapshotCount != 0 {
		t.Fatalf("consultation snapshot count after rejected post-erasure writes = %d, want 0", snapshotCount)
	}
	var (
		consultationStatus   string
		consultationRedacted bool
		billingCipher        string
		erasedAt             string
	)
	if err := testPool.QueryRow(ctx, `
		SELECT status, redacted, billing_ref_ciphertext, erased_at
		FROM consultation.consultation_summaries
		WHERE consultation_id = $1`, consultationID).Scan(&consultationStatus, &consultationRedacted, &billingCipher, &erasedAt); err != nil {
		t.Fatalf("query consultation summary after rejected post-erasure writes: %v", err)
	}
	if consultationStatus != "redacted" || !consultationRedacted || billingCipher != "" || erasedAt == "" {
		t.Fatalf("redacted summary was overwritten: status=%q redacted=%v billing=%q erasedAt=%q",
			consultationStatus, consultationRedacted, billingCipher, erasedAt)
	}

	patient := getPatientJSON(t, patientID)
	if patient["erased"] != true || patient["full_name"] != "" || patient["contact_phone"] != "" {
		t.Fatalf("expected erased patient JSON, got %+v", patient)
	}
	consultation := getConsultationJSON(t, consultationID)
	if consultation["redacted"] != true || consultation["billing_ref"] != "" || consultation["status"] != "redacted" {
		t.Fatalf("expected redacted consultation JSON, got %+v", consultation)
	}

	startErr := testApp.CommandBus.Dispatch(ctx, &consultationpb.StartConsultation{
		ConsultationId: consultationID,
		ClinicianId:    "clinician-2",
		BillingRef:     "bill-post-erasure",
	})
	assertErrorIs(t, startErr, consultationpb.ErrConsultationRedacted)
	if !command.IsRejected(startErr) {
		t.Fatalf("post-redaction start was not classified as command rejection: %v", startErr)
	}
	completeErr := testApp.CommandBus.Dispatch(ctx, &consultationpb.CompleteConsultation{
		ConsultationId: consultationID,
		Outcome:        "recovered",
	})
	assertErrorIs(t, completeErr, consultationpb.ErrConsultationRedacted)
	if !command.IsRejected(completeErr) {
		t.Fatalf("post-redaction complete was not classified as command rejection: %v", completeErr)
	}
	expectStreamEventCount(t, "consultation", "consultation", consultationID, 3)

	err := testApp.CommandBus.Dispatch(ctx, &receptionpb.UpdatePatientContact{
		PatientId:    patientID,
		ContactPhone: "+15550002",
	})
	assertErrorIs(t, err, receptionpb.ErrPatientErased, encryption.ErrKeyDestroyed)

	err = testApp.CommandBus.Dispatch(ctx, &receptionpb.CheckInPatient{
		EntryId:     newID("post-entry"),
		PatientId:   patientID,
		Priority:    "standard",
		VisitReason: "x",
	})
	assertErrorIs(t, err, receptionpb.ErrPatientErased, encryption.ErrKeyDestroyed)

	err = testApp.CommandBus.Dispatch(ctx, &consultationpb.RecordClinicalNote{
		ConsultationId: consultationID,
		NoteId:         "note-post",
		NoteText:       "text",
	})
	assertErrorIs(t, err, consultationpb.ErrPatientErased, encryption.ErrKeyDestroyed)

	unknownPatient := newID("unknown-patient")
	requireErrorBody(t, updateContact(t, "", unknownPatient, "+15550003"), http.StatusNotFound, "not_found")
	requireErrorBody(t, checkInPatient(t, "", newID("unknown-entry"), unknownPatient, "standard", "x"), http.StatusNotFound, "not_found")
	requireErrorBody(t, callAPI(t, http.MethodGet, "/v1/patients/"+unknownPatient, rest.RoleReceptionist, "", ""), http.StatusNotFound, "not_found")
	requireErrorBody(t, callAPI(t, http.MethodGet, "/v1/consultations/"+newID("unknown-consultation"), rest.RoleClinician, "", ""), http.StatusNotFound, "not_found")

	err = testApp.CommandBus.Dispatch(ctx, &receptionpb.UpdatePatientContact{
		PatientId:    unknownPatient,
		ContactPhone: "+15550004",
	})
	assertErrorIs(t, err, receptionpb.ErrPatientNotFound)
	assertErrorNotIs(t, err, encryption.ErrKeyDestroyed, receptionpb.ErrPatientErased)

	err = testApp.CommandBus.Dispatch(ctx, &receptionpb.CheckInPatient{
		EntryId:     newID("unknown-entry"),
		PatientId:   unknownPatient,
		Priority:    "standard",
		VisitReason: "x",
	})
	assertErrorIs(t, err, receptionpb.ErrPatientNotFound)
	assertErrorNotIs(t, err, encryption.ErrKeyDestroyed)

	err = testApp.CommandBus.Dispatch(ctx, &consultationpb.RecordClinicalNote{
		ConsultationId: newID("unknown-consultation"),
		NoteId:         "note-1",
		NoteText:       "text",
	})
	assertErrorIs(t, err, consultationpb.ErrConsultationNotFound)
	assertErrorNotIs(t, err, encryption.ErrKeyDestroyed)
}
