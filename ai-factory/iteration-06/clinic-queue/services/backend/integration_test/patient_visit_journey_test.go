//go:build integration

package integration_test

import (
	"net/http"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

func TestScenario_PatientVisitIdempotentCheckin(t *testing.T) {
	env := newTestEnv(t, true)
	const flowKey = "patient-visit-idempotent-checkin"
	patientID := uuid.New().String()
	clinicID := uuid.New().String()
	visitID := uuid.New().String()
	const room = "Room A"

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		flowKey,
		&receptioncommands.RegisterPatient{
			PatientId:    patientID,
			FullName:     "Grace Hopper",
			Email:        "grace@example.com",
			Phone:        "+15550200",
			RegisteredAt: timestamppb.New(time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	checkIn := &receptioncommands.CheckInPatient{
		ClinicId:    clinicID,
		VisitId:     visitID,
		PatientId:   patientID,
		CheckedInAt: timestamppb.New(time.Date(2026, 3, 4, 9, 5, 0, 0, time.UTC)),
	}
	resp = env.doJSON(t, http.MethodPost, "/v1/reception/check-ins", receptionistToken, flowKey, checkIn)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	// Duplicate check-in for the same visit is an idempotent no-op.
	resp = env.doJSON(t, http.MethodPost, "/v1/reception/check-ins", receptionistToken, flowKey, checkIn)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/queue/next",
		receptionistToken,
		flowKey,
		&receptioncommands.CallNextPatient{
			ClinicId: clinicID,
			Room:     room,
			CalledAt: timestamppb.New(time.Date(2026, 3, 4, 9, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	consultation := env.waitForConsultation(t, visitID, "opened")
	if consultation.GetConsultationId() != visitID ||
		consultation.GetPatientId() != patientID ||
		consultation.GetClinicId() != clinicID ||
		consultation.GetRoom() != room {
		t.Fatalf("unexpected opened consultation: %+v", consultation)
	}
	// Allow async subscriber trace spans to settle before the final flow.
	time.Sleep(100 * time.Millisecond)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitID+"/notes",
		clinicianToken,
		flowKey,
		&consultationcommands.RecordClinicalNotes{
			Notes:      "Patient stable",
			RecordedAt: timestamppb.New(time.Date(2026, 3, 4, 9, 20, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/consultations/"+visitID,
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var consultationResp consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &consultationResp)
	got := consultationResp.GetConsultation()
	if got.GetStatus() != "notes_recorded" || got.GetNotes() != "Patient stable" {
		t.Fatalf("unexpected consultation after notes: %+v", got)
	}
	if got.GetVersion() != 2 {
		t.Fatalf("consultation version = %d, want 2", got.GetVersion())
	}

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/clinics/"+clinicID+"/queue",
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var queueResp receptionqueries.GetClinicQueueResponse
	decodeProtoJSON(t, resp, &queueResp)
	if len(queueResp.GetEntries()) != 1 {
		t.Fatalf("queue entries = %d, want 1", len(queueResp.GetEntries()))
	}
	entry := queueResp.GetEntries()[0]
	if entry.GetVisitId() != visitID || entry.GetStatus() != "called" || entry.GetRoom() != room {
		t.Fatalf("unexpected queue entry: %+v", entry)
	}
	if entry.GetCalledAt() == nil || entry.GetCheckedInAt() == nil {
		t.Fatalf("expected queue timestamps on %+v", entry)
	}
}
