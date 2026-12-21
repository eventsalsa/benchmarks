//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionevents "clinicqueue/internal/component/reception/public/events"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

func TestUUIDCanonicalizationMixedCaseRoundTrip(t *testing.T) {
	env := newTestEnv(t, false)
	const (
		patientIDLower = "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d"
		clinicIDLower  = "b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c5d6e"
		visitIDLower   = "c3d4e5f6-a7b8-4c9d-8e1f-2a3b4c5d6e7f"
		fullName       = "Canonical Patient"
		email          = "canonical.patient@example.com"
		phone          = "+15551234"
		room           = "Room U"
		notes          = "Canonical clinical notes"
	)
	patientIDUpper := strings.ToUpper(patientIDLower)
	clinicIDUpper := strings.ToUpper(clinicIDLower)
	visitIDUpper := strings.ToUpper(visitIDLower)

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId:    patientIDUpper,
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			RegisteredAt: timestamppb.New(time.Date(2026, 5, 6, 8, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients/"+patientIDUpper,
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var patientResp receptionqueries.GetPatientByIDResponse
	decodeProtoJSON(t, resp, &patientResp)
	patient := patientResp.GetPatient()
	if patient.GetPatientId() != patientIDLower {
		t.Fatalf("patient_id = %q, want %q", patient.GetPatientId(), patientIDLower)
	}
	if patient.GetFullName() != fullName || patient.GetEmail() != email || patient.GetPhone() != phone {
		t.Fatalf("patient PII not decrypted: %+v", patient)
	}

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/check-ins",
		receptionistToken,
		"",
		&receptioncommands.CheckInPatient{
			ClinicId:    clinicIDUpper,
			VisitId:     visitIDUpper,
			PatientId:   patientIDUpper,
			CheckedInAt: timestamppb.New(time.Date(2026, 5, 6, 8, 5, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/queue/next",
		receptionistToken,
		"",
		&receptioncommands.CallNextPatient{
			ClinicId: clinicIDUpper,
			Room:     room,
			CalledAt: timestamppb.New(time.Date(2026, 5, 6, 8, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	opened := env.waitForConsultation(t, visitIDUpper, "opened")
	if opened.GetConsultationId() != visitIDLower ||
		opened.GetVisitId() != visitIDLower ||
		opened.GetPatientId() != patientIDLower ||
		opened.GetClinicId() != clinicIDLower ||
		opened.GetRoom() != room {
		t.Fatalf("unexpected opened consultation: %+v", opened)
	}

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitIDUpper+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      notes,
			RecordedAt: timestamppb.New(time.Date(2026, 5, 6, 8, 20, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/consultations/"+visitIDUpper,
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var consultationResp consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &consultationResp)
	consultation := consultationResp.GetConsultation()
	if consultation.GetConsultationId() != visitIDLower ||
		consultation.GetPatientId() != patientIDLower ||
		consultation.GetClinicId() != clinicIDLower {
		t.Fatalf("consultation IDs not canonicalized: %+v", consultation)
	}
	if consultation.GetStatus() != "notes_recorded" || consultation.GetNotes() != notes {
		t.Fatalf("consultation notes not decrypted: %+v", consultation)
	}

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/clinics/"+clinicIDUpper+"/queue",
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
	if entry.GetClinicId() != clinicIDLower ||
		entry.GetVisitId() != visitIDLower ||
		entry.GetPatientId() != patientIDLower ||
		entry.GetStatus() != "called" {
		t.Fatalf("unexpected canonical queue entry: %+v", entry)
	}
}

func TestPatientCalledContractCanonicalizesUUIDs(t *testing.T) {
	env := newTestEnv(t, false)
	const (
		patientIDLower = "d4e5f6a7-b8c9-4d0e-9f1a-2b3c4d5e6f70"
		clinicIDLower  = "e5f6a7b8-c9d0-4e1f-8a2b-3c4d5e6f7081"
		visitIDLower   = "f6a7b8c9-d0e1-4f2a-9b3c-4d5e6f708192"
		notes          = "Notes after mixed-case contract"
	)
	patientIDUpper := strings.ToUpper(patientIDLower)
	clinicIDUpper := strings.ToUpper(clinicIDLower)
	visitIDUpper := strings.ToUpper(visitIDLower)

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: patientIDLower,
			FullName:  "Contract Patient",
			Email:     "contract.patient@example.com",
			Phone:     "+15551235",
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	payload, err := proto.Marshal(&receptionevents.PatientCalledV1{
		ClinicId:  clinicIDUpper,
		VisitId:   visitIDUpper,
		PatientId: patientIDUpper,
		Room:      "Room C",
		CalledAt:  timestamppb.New(time.Date(2026, 5, 7, 8, 0, 0, 0, time.UTC)),
	})
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}
	if err := env.rt.Broker().Publish(
		receptionevents.PatientCalledV1Topic,
		message.NewMessage(uuid.New().String(), payload),
	); err != nil {
		t.Fatalf("publish contract: %v", err)
	}

	opened := env.waitForConsultation(t, visitIDLower, "opened")
	if opened.GetConsultationId() != visitIDLower ||
		opened.GetVisitId() != visitIDLower ||
		opened.GetPatientId() != patientIDLower ||
		opened.GetClinicId() != clinicIDLower {
		t.Fatalf("contract UUIDs not canonicalized: %+v", opened)
	}

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitIDUpper+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      notes,
			RecordedAt: timestamppb.New(time.Date(2026, 5, 7, 8, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/consultations/"+visitIDUpper,
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var consultationResp consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &consultationResp)
	if consultationResp.GetConsultation().GetNotes() != notes {
		t.Fatalf("notes not decrypted: %+v", consultationResp.GetConsultation())
	}
}

func TestMalformedUUIDRequestsReturnClientErrors(t *testing.T) {
	env := newTestEnv(t, false)
	cases := []struct {
		name   string
		method string
		path   string
		token  string
		body   proto.Message
		want   int
	}{
		{
			name:   "queue query with malformed clinic id",
			method: http.MethodGet,
			path:   "/v1/reception/clinics/not-a-uuid/queue",
			token:  receptionistToken,
			want:   http.StatusBadRequest,
		},
		{
			name:   "register patient with malformed patient id",
			method: http.MethodPost,
			path:   "/v1/reception/patients",
			token:  receptionistToken,
			body: &receptioncommands.RegisterPatient{
				PatientId: "not-a-uuid",
				FullName:  "Malformed Patient",
				Email:     "malformed@example.com",
				Phone:     "+15550009",
			},
			want: http.StatusBadRequest,
		},
		{
			name:   "call next patient with malformed clinic id",
			method: http.MethodPost,
			path:   "/v1/reception/queue/next",
			token:  receptionistToken,
			body: &receptioncommands.CallNextPatient{
				ClinicId: "not-a-uuid",
				Room:     "Room 1",
			},
			want: http.StatusBadRequest,
		},
		{
			name:   "check-in with malformed uuids",
			method: http.MethodPost,
			path:   "/v1/reception/check-ins",
			token:  receptionistToken,
			body: &receptioncommands.CheckInPatient{
				ClinicId:  "not-a-clinic",
				VisitId:   "not-a-visit",
				PatientId: "not-a-patient",
			},
			want: http.StatusBadRequest,
		},
		{
			name:   "patient lookup with malformed patient id",
			method: http.MethodGet,
			path:   "/v1/reception/patients/not-a-uuid",
			token:  receptionistToken,
			want:   http.StatusNotFound,
		},
		{
			name:   "consultation lookup with malformed consultation id",
			method: http.MethodGet,
			path:   "/v1/consultations/not-a-uuid",
			token:  clinicianToken,
			want:   http.StatusNotFound,
		},
		{
			name:   "record clinical notes with malformed consultation id",
			method: http.MethodPost,
			path:   "/v1/consultations/not-a-uuid/notes",
			token:  clinicianToken,
			body:   &consultationcommands.RecordClinicalNotes{Notes: "malformed"},
			want:   http.StatusNotFound,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.doJSON(t, tc.method, tc.path, tc.token, "", tc.body)
			requireStatus(t, resp, tc.want)
			discardBody(resp)
		})
	}
}

func TestPatientCalledInvalidUUIDGoesToDLQ(t *testing.T) {
	env := newTestEnv(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dlqTopic := receptionevents.PatientCalledV1Topic + ".dlq"
	dlqMessages, err := env.rt.Broker().Subscribe(ctx, dlqTopic)
	if err != nil {
		t.Fatalf("subscribe dlq: %v", err)
	}

	payload, err := proto.Marshal(&receptionevents.PatientCalledV1{
		ClinicId:  "b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c5d6e",
		VisitId:   "not-a-uuid",
		PatientId: "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d",
		Room:      "Room X",
	})
	if err != nil {
		t.Fatalf("marshal contract: %v", err)
	}
	msg := message.NewMessage(uuid.New().String(), payload)
	if err := env.rt.Broker().Publish(receptionevents.PatientCalledV1Topic, msg); err != nil {
		t.Fatalf("publish invalid uuid contract: %v", err)
	}

	select {
	case received := <-dlqMessages:
		if received == nil {
			t.Fatal("received nil DLQ message")
		}
		if string(received.Payload) != string(payload) {
			t.Fatalf("dlq payload mismatch")
		}
		if received.Metadata.Get(middleware.ReasonForPoisonedKey) == "" {
			t.Fatal("expected poison reason metadata on DLQ message")
		}
		received.Ack()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for invalid UUID contract in DLQ")
	}
}
