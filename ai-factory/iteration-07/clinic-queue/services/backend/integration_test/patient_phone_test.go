//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption/hash"

	receptionpb "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func TestDuplicatePatientPhoneRejectionAndRelease(t *testing.T) {
	ctx := context.Background()
	phoneA := "+1555" + newID("dup-phone")
	phoneAUpper := strings.ToUpper(phoneA)
	patientA := newID("dup-patient-a")
	patientB := newID("dup-patient-b")

	expectStatus(t, registerPatient(t, "", patientA, "Duplicate Phone A", phoneA), http.StatusNoContent)
	requireErrorBody(t, registerPatient(t, "", patientB, "Duplicate Phone B", "  "+phoneAUpper+"  "), http.StatusConflict, "conflict")
	expectStreamEventCount(t, "reception", "patient", patientB, 0)

	var directoryCount, keyCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM reception.patient_directory WHERE patient_id = $1`, patientB).Scan(&directoryCount); err != nil {
		t.Fatalf("count duplicate patient directory row: %v", err)
	}
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = 'patient' AND scope_id = $1`, patientB).Scan(&keyCount); err != nil {
		t.Fatalf("count duplicate patient key rows: %v", err)
	}
	if directoryCount != 0 || keyCount != 0 {
		t.Fatalf("duplicate patient side effects: directory=%d keys=%d, want 0/0", directoryCount, keyCount)
	}

	patientC := newID("dup-patient-c")
	patientD := newID("dup-patient-d")
	phoneC := "+1555" + newID("dup-phone-c")
	phoneD := "+1555" + newID("dup-phone-d")
	registerPatientOK(t, patientC, "Duplicate Phone C", phoneC)
	registerPatientOK(t, patientD, "Duplicate Phone D", phoneD)
	requireErrorBody(t, updateContact(t, "", patientD, " "+strings.ToUpper(phoneC)+" "), http.StatusConflict, "conflict")
	expectStreamEventCount(t, "reception", "patient", patientD, 1)
	if got := getPatientJSON(t, patientD)["contact_phone"]; got != phoneD {
		t.Fatalf("patient D contact_phone after rejected duplicate update = %v, want %q", got, phoneD)
	}

	directErr := testApp.CommandBus.Dispatch(ctx, &receptionpb.UpdatePatientContact{
		PatientId:    patientD,
		ContactPhone: phoneC,
	})
	assertErrorIs(t, directErr, receptionpb.ErrPhoneAlreadyInUse)
	if !command.IsRejected(directErr) {
		t.Fatalf("duplicate phone update was not classified as command rejection: %v", directErr)
	}
	expectStreamEventCount(t, "reception", "patient", patientD, 1)

	expectStatus(t, erasePatient(t, "", patientA), http.StatusNoContent)
	waitForCondition(t, "patient A phone_bidx cleared", func() bool {
		var isNull bool
		if err := testPool.QueryRow(ctx,
			`SELECT phone_bidx IS NULL FROM reception.patient_directory WHERE patient_id = $1`, patientA).Scan(&isNull); err != nil {
			return false
		}
		return isNull
	})
	expectStatus(t, registerPatient(t, "", patientB, "Duplicate Phone B", "  "+phoneAUpper+"  "), http.StatusNoContent)
	expectStreamEventCount(t, "reception", "patient", patientB, 1)
	if got := getPatientJSON(t, patientB)["contact_phone"]; got != phoneAUpper {
		t.Fatalf("patient B contact_phone after phone release = %v, want %q", got, phoneAUpper)
	}
	var phoneBIndexed bool
	if err := testPool.QueryRow(ctx,
		`SELECT phone_bidx IS NOT NULL FROM reception.patient_directory WHERE patient_id = $1`, patientB).Scan(&phoneBIndexed); err != nil {
		t.Fatalf("query patient B phone_bidx: %v", err)
	}
	if !phoneBIndexed {
		t.Fatal("expected patient B phone_bidx to be populated after reusing released phone")
	}
}

func TestEmptyPhoneRegistrationAndContactReadBack(t *testing.T) {
	ctx := context.Background()
	emptyOne := newID("empty-phone-one")
	emptyTwo := newID("empty-phone-two")
	expectStatus(t, registerPatient(t, "", emptyOne, "No Phone One", "   "), http.StatusNoContent)
	expectStatus(t, registerPatient(t, "", emptyTwo, "No Phone Two", ""), http.StatusNoContent)
	for _, patientID := range []string{emptyOne, emptyTwo} {
		if got := getPatientJSON(t, patientID)["contact_phone"]; got != "" {
			t.Fatalf("empty-phone patient %s contact_phone = %v, want empty", patientID, got)
		}
		var isNull bool
		if err := testPool.QueryRow(ctx,
			`SELECT phone_bidx IS NULL FROM reception.patient_directory WHERE patient_id = $1`, patientID).Scan(&isNull); err != nil {
			t.Fatalf("query %s phone_bidx: %v", patientID, err)
		}
		if !isNull {
			t.Fatalf("empty-phone patient %s phone_bidx must be NULL", patientID)
		}
		expectStreamEventCount(t, "reception", "patient", patientID, 1)
	}

	patientID := newID("contact-readback")
	registeredPhone := "+1555" + newID("initial-phone")
	updatedPhone := "+1555" + newID("updated-phone")
	registerPatientOK(t, patientID, "Contact Read Back", " "+registeredPhone+" ")
	if got := getPatientJSON(t, patientID)["contact_phone"]; got != registeredPhone {
		t.Fatalf("registered contact_phone = %v, want trimmed %q", got, registeredPhone)
	}
	expectStatus(t, updateContact(t, "", patientID, "  "+updatedPhone+"  "), http.StatusNoContent)
	patient := getPatientJSON(t, patientID)
	if patient["contact_phone"] != updatedPhone {
		t.Fatalf("updated contact_phone = %v, want %q", patient["contact_phone"], updatedPhone)
	}
	if updatedAt, _ := patient["updated_at"].(string); updatedAt == "" {
		t.Fatalf("expected non-empty updated_at in patient response: %+v", patient)
	}
	expectedIndex := hash.NewHMACHasher(testConfig.PhoneBlindIndexSecret).Hash(strings.ToLower(strings.TrimSpace(updatedPhone)))
	var storedPhone, storedIndex string
	if err := testPool.QueryRow(ctx,
		`SELECT contact_phone, phone_bidx FROM reception.patient_directory WHERE patient_id = $1`, patientID).Scan(&storedPhone, &storedIndex); err != nil {
		t.Fatalf("query contact readback directory row: %v", err)
	}
	if storedPhone != updatedPhone || storedIndex != expectedIndex {
		t.Fatalf("directory row = phone %q bidx %q, want %q and %q", storedPhone, storedIndex, updatedPhone, expectedIndex)
	}
	expectStreamEventCount(t, "reception", "patient", patientID, 2)

	requireErrorBody(t, updateContact(t, "", patientID, "   "), http.StatusBadRequest, "invalid_request")
	if got := getPatientJSON(t, patientID)["contact_phone"]; got != updatedPhone {
		t.Fatalf("contact_phone changed after invalid empty update: %v", got)
	}
	expectStreamEventCount(t, "reception", "patient", patientID, 2)
}
