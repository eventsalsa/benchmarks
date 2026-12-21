//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"

	consultationdomain "clinicqueue/internal/component/consultation/domain"
	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptiondomain "clinicqueue/internal/component/reception/domain"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
)

func TestScenario_ConsultationNotesRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+uuid.New().String()+"/notes",
		clinicianToken,
		"consultation-notes-rejected",
		&consultationcommands.RecordClinicalNotes{
			Notes:      "should be rejected",
			RecordedAt: timestamppb.New(time.Date(2026, 4, 5, 8, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)
}

func openConsultationForTest(
	t *testing.T,
	env *testEnv,
	fullName, email, phone, room string,
) (patientID, clinicID, visitID string) {
	t.Helper()
	patientID = uuid.New().String()
	clinicID = uuid.New().String()
	visitID = uuid.New().String()

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId:    patientID,
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			RegisteredAt: timestamppb.New(time.Date(2026, 4, 5, 8, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/check-ins",
		receptionistToken,
		"",
		&receptioncommands.CheckInPatient{
			ClinicId:    clinicID,
			VisitId:     visitID,
			PatientId:   patientID,
			CheckedInAt: timestamppb.New(time.Date(2026, 4, 5, 8, 5, 0, 0, time.UTC)),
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
			ClinicId: clinicID,
			Room:     room,
			CalledAt: timestamppb.New(time.Date(2026, 4, 5, 8, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	env.waitForConsultation(t, visitID, "opened")
	time.Sleep(100 * time.Millisecond)
	return patientID, clinicID, visitID
}

func TestEncryptedColumnsAndEventsContainNoPlaintext(t *testing.T) {
	env := newTestEnv(t, false)
	ctx := context.Background()
	const (
		fullName = "Secret Patient"
		email    = "secret.patient@example.com"
		phone    = "+15550188"
		notes    = "Highly confidential clinical notes"
	)
	patientID, _, visitID := openConsultationForTest(t, env, fullName, email, phone, "Room B")

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitID+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      notes,
			RecordedAt: timestamppb.New(time.Date(2026, 4, 5, 8, 20, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	// Persist a patient snapshot so reception.snapshots can be checked too.
	var loaded snapshot.Result[receptiondomain.Patient]
	err := cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		loaded, loadErr = env.rt.PatientRepository().LoadSnapshotResult(ctx, tx, patientID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load patient state: %v", err)
	}
	err = cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		return env.rt.PatientRepository().SaveSnapshotState(
			ctx, tx, patientID, loaded.StreamVersion, loaded.State,
		)
	})
	if err != nil {
		t.Fatalf("save patient snapshot: %v", err)
	}

	var receptionPayload []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT payload FROM reception.events WHERE event_type = 'PatientRegistered' AND stream_id = $1`,
		patientID,
	).Scan(&receptionPayload); err != nil {
		t.Fatalf("read reception event payload: %v", err)
	}
	assertNoPlaintext(t, receptionPayload, fullName, email, phone)

	var fullNameEnc, emailEnc, phoneEnc []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT full_name_enc, email_enc, phone_enc FROM reception.patients WHERE patient_id = $1::uuid`,
		patientID,
	).Scan(&fullNameEnc, &emailEnc, &phoneEnc); err != nil {
		t.Fatalf("read reception patient row: %v", err)
	}
	assertNoPlaintext(t, fullNameEnc, fullName, email, phone)
	assertNoPlaintext(t, emailEnc, fullName, email, phone)
	assertNoPlaintext(t, phoneEnc, fullName, email, phone)

	var consultationPayload []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT payload FROM consultation.events WHERE event_type = 'ClinicalNotesRecorded' AND stream_id = $1`,
		visitID,
	).Scan(&consultationPayload); err != nil {
		t.Fatalf("read consultation event payload: %v", err)
	}
	assertNoPlaintext(t, consultationPayload, notes)

	var notesEnc []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT notes_enc FROM consultation.consultations WHERE consultation_id = $1::uuid`,
		visitID,
	).Scan(&notesEnc); err != nil {
		t.Fatalf("read consultation row: %v", err)
	}
	assertNoPlaintext(t, notesEnc, notes)

	var snapshotPayload []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT payload FROM reception.snapshots WHERE stream_type = 'Patient' AND stream_id = $1`,
		patientID,
	).Scan(&snapshotPayload); err != nil {
		t.Fatalf("read reception snapshot payload: %v", err)
	}
	assertNoPlaintext(t, snapshotPayload, fullName, email, phone)
}

func TestConsultationSnapshotRoundTrip(t *testing.T) {
	env := newTestEnv(t, false)
	ctx := context.Background()
	const (
		notes = "Follow up in two weeks"
		room  = "Room C"
	)
	patientID, clinicID, consultationID := openConsultationForTest(
		t, env, "Snapshot Consultation Patient", "snapshot.consult@example.com", "+15550177", room,
	)

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+consultationID+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      notes,
			RecordedAt: timestamppb.New(time.Date(2026, 4, 5, 8, 30, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/consultations/"+consultationID,
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var queryResp consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &queryResp)
	if queryResp.GetConsultation().GetNotes() != notes {
		t.Fatalf("query notes = %q, want %q", queryResp.GetConsultation().GetNotes(), notes)
	}

	var before snapshot.Result[consultationdomain.Consultation]
	err := cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		before, loadErr = env.rt.ConsultationRepository().LoadSnapshotResult(ctx, tx, consultationID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load consultation before snapshot: %v", err)
	}
	if before.SnapshotHit {
		t.Fatal("expected consultation snapshot miss before save")
	}
	if before.StreamVersion != 2 || before.State.Notes != notes {
		t.Fatalf("unexpected loaded consultation: version=%d state=%+v", before.StreamVersion, before.State)
	}
	if before.State.VisitID != consultationID || before.State.PatientID != patientID ||
		before.State.ClinicID != clinicID || before.State.Room != room {
		t.Fatalf("unexpected consultation routing fields: %+v", before.State)
	}

	err = cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		return env.rt.ConsultationRepository().SaveSnapshotState(
			ctx, tx, consultationID, before.StreamVersion, before.State,
		)
	})
	if err != nil {
		t.Fatalf("save consultation snapshot: %v", err)
	}

	var payload []byte
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT payload FROM consultation.snapshots WHERE stream_type = 'Consultation' AND stream_id = $1`,
		consultationID,
	).Scan(&payload); err != nil {
		t.Fatalf("read consultation snapshot payload: %v", err)
	}
	assertNoPlaintext(t, payload, notes)
	if !strings.Contains(string(payload), patientID) {
		t.Fatalf("expected plaintext routing fields in consultation snapshot payload: %s", string(payload))
	}

	var after snapshot.Result[consultationdomain.Consultation]
	err = cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		after, loadErr = env.rt.ConsultationRepository().LoadSnapshotResult(ctx, tx, consultationID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load consultation snapshot: %v", err)
	}
	if !after.SnapshotHit {
		t.Fatal("expected consultation snapshot hit after save")
	}
	if after.StreamVersion != before.StreamVersion || after.State.Notes != notes {
		t.Fatalf("unexpected snapshot reload: version=%d state=%+v", after.StreamVersion, after.State)
	}
}
