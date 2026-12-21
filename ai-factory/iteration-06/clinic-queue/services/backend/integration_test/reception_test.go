//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"

	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	receptiondomain "clinicqueue/internal/component/reception/domain"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionevents "clinicqueue/internal/component/reception/public/events"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

func TestScenario_RegisterPatient(t *testing.T) {
	env := newTestEnv(t, true)
	patientID := uuid.New().String()
	registeredAt := time.Date(2026, 2, 3, 10, 15, 0, 0, time.UTC)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"register-patient",
		&receptioncommands.RegisterPatient{
			PatientId:    patientID,
			FullName:     "Ada Lovelace",
			Email:        "ada@example.com",
			Phone:        "+15550100",
			RegisteredAt: timestamppb.New(registeredAt),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	patient := env.getPatientByID(t, patientID)
	if patient.GetPatientId() != patientID {
		t.Fatalf("patient id = %q, want %q", patient.GetPatientId(), patientID)
	}
	if patient.GetFullName() != "Ada Lovelace" || patient.GetEmail() != "ada@example.com" {
		t.Fatalf("unexpected patient query result: %+v", patient)
	}
	if patient.GetVersion() != 1 {
		t.Fatalf("patient version = %d, want 1", patient.GetVersion())
	}
}

func TestScenario_RegisterPatientRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"register-patient-rejected",
		&receptioncommands.RegisterPatient{
			PatientId: uuid.New().String(),
			FullName:  "",
			Email:     "rejected@example.com",
			Phone:     "+15550101",
		},
	)
	requireStatus(t, resp, http.StatusBadRequest)
	discardBody(resp)
}

func TestScenario_CheckInUnknownPatientRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/check-ins",
		receptionistToken,
		"check-in-unknown-patient-rejected",
		&receptioncommands.CheckInPatient{
			ClinicId:  uuid.New().String(),
			VisitId:   uuid.New().String(),
			PatientId: uuid.New().String(),
		},
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)
}

func TestScenario_CallEmptyQueueRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/queue/next",
		receptionistToken,
		"call-empty-queue-rejected",
		&receptioncommands.CallNextPatient{
			ClinicId: uuid.New().String(),
			Room:     "Room 1",
		},
	)
	requireStatus(t, resp, http.StatusConflict)
	discardBody(resp)
}

func TestScenario_ErasePatientIdempotent(t *testing.T) {
	env := newTestEnv(t, true)
	const flowKey = "erase-patient-idempotent"
	patientID := uuid.New().String()

	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		flowKey,
		&receptioncommands.RegisterPatient{
			PatientId:    patientID,
			FullName:     "Erasure Patient",
			Email:        "erasure.patient@example.com",
			Phone:        "+15550300",
			RegisteredAt: timestamppb.New(time.Date(2026, 2, 4, 10, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	erasePath := "/v1/reception/patients/" + patientID + "/erase"
	eraseBody := &receptioncommands.ErasePatient{
		PatientId: patientID,
		ErasedAt:  timestamppb.New(time.Date(2026, 2, 4, 10, 15, 0, 0, time.UTC)),
	}
	resp = env.doJSON(t, http.MethodPost, erasePath, privacyOfficerToken, flowKey, eraseBody)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	// Duplicate erasure is an idempotent no-op.
	resp = env.doJSON(t, http.MethodPost, erasePath, privacyOfficerToken, flowKey, eraseBody)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)
}

func TestScenario_EraseUnknownPatientRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients/"+uuid.New().String()+"/erase",
		privacyOfficerToken,
		"erase-unknown-patient-rejected",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)
}

func TestScenario_KioskTokenRevokeAndReissue(t *testing.T) {
	env := newTestEnv(t, true)
	const flowKey = "kiosk-token-revoke-and-reissue"
	kioskID := uuid.New().String()
	issuePath := "/v1/reception/kiosks/" + kioskID + "/token"
	revokePath := "/v1/reception/kiosks/" + kioskID + "/revoke"

	resp := env.doJSON(
		t,
		http.MethodPost,
		issuePath,
		receptionistToken,
		flowKey,
		&receptioncommands.IssueKioskToken{
			KioskId:     kioskID,
			TokenSecret: "kiosk-secret-one",
			IssuedAt:    timestamppb.New(time.Date(2026, 2, 4, 11, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	revokeBody := &receptioncommands.RevokeKioskToken{
		KioskId:   kioskID,
		RevokedAt: timestamppb.New(time.Date(2026, 2, 4, 11, 5, 0, 0, time.UTC)),
	}
	resp = env.doJSON(t, http.MethodPost, revokePath, receptionistToken, flowKey, revokeBody)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	// Duplicate revocation is an idempotent no-op.
	resp = env.doJSON(t, http.MethodPost, revokePath, receptionistToken, flowKey, revokeBody)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		issuePath,
		receptionistToken,
		flowKey,
		&receptioncommands.IssueKioskToken{
			KioskId:     kioskID,
			TokenSecret: "kiosk-secret-two",
			IssuedAt:    timestamppb.New(time.Date(2026, 2, 4, 11, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)
}

func TestScenario_RevokeMissingKioskRejected(t *testing.T) {
	env := newTestEnv(t, true)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/kiosks/"+uuid.New().String()+"/revoke",
		receptionistToken,
		"revoke-missing-kiosk-rejected",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)
}

func TestHTTPAuthAndRoleEnforcement(t *testing.T) {
	env := newTestEnv(t, false)
	patientID := uuid.New().String()
	clinicID := uuid.New().String()
	consultationID := uuid.New().String()

	registerBody := &receptioncommands.RegisterPatient{
		PatientId: patientID,
		FullName:  "Auth Patient",
		Email:     "auth@example.com",
		Phone:     "+15550102",
	}
	cases := []struct {
		name   string
		method string
		path   string
		token  string
		body   proto.Message
		want   int
	}{
		{
			name:   "missing token on reception write",
			method: http.MethodPost,
			path:   "/v1/reception/patients",
			token:  "",
			body:   registerBody,
			want:   http.StatusUnauthorized,
		},
		{
			name:   "invalid token on reception write",
			method: http.MethodPost,
			path:   "/v1/reception/patients",
			token:  "bogus-token",
			body:   registerBody,
			want:   http.StatusUnauthorized,
		},
		{
			name:   "clinician cannot register patient",
			method: http.MethodPost,
			path:   "/v1/reception/patients",
			token:  clinicianToken,
			body:   registerBody,
			want:   http.StatusForbidden,
		},
		{
			name:   "observer cannot call next patient",
			method: http.MethodPost,
			path:   "/v1/reception/queue/next",
			token:  observerToken,
			body:   &receptioncommands.CallNextPatient{ClinicId: clinicID, Room: "Room 1"},
			want:   http.StatusForbidden,
		},
		{
			name:   "receptionist cannot record clinical notes",
			method: http.MethodPost,
			path:   "/v1/consultations/" + consultationID + "/notes",
			token:  receptionistToken,
			body:   &consultationcommands.RecordClinicalNotes{Notes: "denied"},
			want:   http.StatusForbidden,
		},
		{
			name:   "missing token on patient read",
			method: http.MethodGet,
			path:   "/v1/reception/patients/" + patientID,
			token:  "",
			want:   http.StatusUnauthorized,
		},
		{
			name:   "invalid token on queue read",
			method: http.MethodGet,
			path:   "/v1/reception/clinics/" + clinicID + "/queue",
			token:  "invalid",
			want:   http.StatusUnauthorized,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := env.doJSON(t, tc.method, tc.path, tc.token, "", tc.body)
			requireStatus(t, resp, tc.want)
			discardBody(resp)
		})
	}

	// Denied writes must not have dispatched commands or persisted state.
	resp := env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients/"+patientID,
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)

	// Any authenticated role may read.
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/clinics/"+clinicID+"/queue",
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	discardBody(resp)
}

func TestDuplicateContactCanonicalizationAndLookup(t *testing.T) {
	env := newTestEnv(t, false)
	patientA := uuid.New().String()
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: patientA,
			FullName:  "Ada Lovelace",
			Email:     "  Ada.Lovelace@Example.COM  ",
			Phone:     "+1 (555) 123-4567",
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: uuid.New().String(),
			FullName:  "Duplicate Email",
			Email:     "ada.lovelace@example.com",
			Phone:     "+15559990000",
		},
	)
	requireStatus(t, resp, http.StatusConflict)
	discardBody(resp)

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: uuid.New().String(),
			FullName:  "Duplicate Phone",
			Email:     "other@example.com",
			Phone:     " +1-555-123-4567 ",
		},
	)
	requireStatus(t, resp, http.StatusConflict)
	discardBody(resp)

	emailQuery := url.Values{}
	emailQuery.Set("email", " ADA.LOVELACE@EXAMPLE.COM ")
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients?"+emailQuery.Encode(),
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var byEmail receptionqueries.FindPatientByEmailResponse
	decodeProtoJSON(t, resp, &byEmail)
	if byEmail.GetPatient().GetPatientId() != patientA {
		t.Fatalf("find by email id = %q, want %q", byEmail.GetPatient().GetPatientId(), patientA)
	}

	phoneQuery := url.Values{}
	phoneQuery.Set("phone", " +1-555-123-4567 ")
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients?"+phoneQuery.Encode(),
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var byPhone receptionqueries.FindPatientByPhoneResponse
	decodeProtoJSON(t, resp, &byPhone)
	if byPhone.GetPatient().GetPatientId() != patientA {
		t.Fatalf("find by phone id = %q, want %q", byPhone.GetPatient().GetPatientId(), patientA)
	}

	missingQuery := url.Values{}
	missingQuery.Set("email", "nobody@example.com")
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients?"+missingQuery.Encode(),
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)
}

func TestPatientSnapshotRoundTrip(t *testing.T) {
	env := newTestEnv(t, false)
	ctx := context.Background()
	patientID := uuid.New().String()
	const (
		fullName = "Snapshot Patient"
		email    = "snapshot.patient@example.com"
		phone    = "+15550199"
	)
	resp := env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: patientID,
			FullName:  fullName,
			Email:     email,
			Phone:     phone,
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	var before snapshot.Result[receptiondomain.Patient]
	err := cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		before, loadErr = env.rt.PatientRepository().LoadSnapshotResult(ctx, tx, patientID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load patient before snapshot: %v", err)
	}
	if before.SnapshotHit {
		t.Fatal("expected snapshot miss before save")
	}
	if before.StreamVersion != 1 || before.State.FullName != fullName {
		t.Fatalf("unexpected loaded state: version=%d state=%+v", before.StreamVersion, before.State)
	}

	err = cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		return env.rt.PatientRepository().SaveSnapshotState(
			ctx, tx, patientID, before.StreamVersion, before.State,
		)
	})
	if err != nil {
		t.Fatalf("save patient snapshot: %v", err)
	}

	var after snapshot.Result[receptiondomain.Patient]
	err = cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		after, loadErr = env.rt.PatientRepository().LoadSnapshotResult(ctx, tx, patientID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load patient snapshot: %v", err)
	}
	if !after.SnapshotHit {
		t.Fatal("expected snapshot hit after save")
	}
	if after.StreamVersion != before.StreamVersion {
		t.Fatalf("snapshot version = %d, want %d", after.StreamVersion, before.StreamVersion)
	}
	if after.State.FullName != fullName || after.State.Email != email || after.State.Phone != phone {
		t.Fatalf("snapshot state mismatch: %+v", after.State)
	}

	var payload []byte
	err = env.rt.Pool().QueryRow(
		ctx,
		`SELECT payload FROM reception.snapshots WHERE stream_type = 'Patient' AND stream_id = $1`,
		patientID,
	).Scan(&payload)
	if err != nil {
		t.Fatalf("read patient snapshot payload: %v", err)
	}
	assertNoPlaintext(t, payload, fullName, email, phone)
}

func TestPermanentDecodeFailureGoesToDLQ(t *testing.T) {
	env := newTestEnv(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dlqTopic := receptionevents.PatientCalledV1Topic + ".dlq"
	dlqMessages, err := env.rt.Broker().Subscribe(ctx, dlqTopic)
	if err != nil {
		t.Fatalf("subscribe dlq: %v", err)
	}

	malformed := "{not-valid-protobuf-payload"
	msg := message.NewMessage(uuid.New().String(), []byte(malformed))
	if err := env.rt.Broker().Publish(receptionevents.PatientCalledV1Topic, msg); err != nil {
		t.Fatalf("publish malformed contract: %v", err)
	}

	select {
	case received := <-dlqMessages:
		if received == nil {
			t.Fatal("received nil DLQ message")
		}
		if string(received.Payload) != malformed {
			t.Fatalf("dlq payload = %q, want %q", string(received.Payload), malformed)
		}
		if received.Metadata.Get(middleware.ReasonForPoisonedKey) == "" {
			t.Fatal("expected poison reason metadata on DLQ message")
		}
		received.Ack()
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for DLQ message")
	}
}
