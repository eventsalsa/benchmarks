//go:build integration

package integration_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	consultationeventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
	consultationcommands "clinicqueue/internal/component/consultation/public/commands"
	consultationqueries "clinicqueue/internal/component/consultation/public/queries"
	receptiondomain "clinicqueue/internal/component/reception/domain"
	receptioneventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

func countScopeRows(t *testing.T, ctx context.Context, env *testEnv, table, scope, scopeID string) int {
	t.Helper()
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE scope = $1 AND scope_id = $2`, table)
	if err := env.rt.Pool().QueryRow(ctx, query, scope, scopeID).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func TestPatientErasureFullGDPRFlow(t *testing.T) {
	env := newTestEnv(t, false)
	ctx := context.Background()

	patientID := uuid.New().String()
	clinicID := uuid.New().String()
	visitID := uuid.New().String()
	const (
		fullName = "GDPR Erasure Patient"
		email    = "gdpr.patient@example.com"
		phone    = "+15550111"
		room     = "Room G"
		notes    = "Highly sensitive clinical notes"
	)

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
			RegisteredAt: timestamppb.New(time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)

	// Warm the caching keyring via a patient read before erasure.
	patient := env.getPatientByID(t, patientID)
	if patient.GetFullName() != fullName || patient.GetEmail() != email || patient.GetPhone() != phone {
		t.Fatalf("patient PII not decrypted before erasure: %+v", patient)
	}
	if patient.GetErased() {
		t.Fatalf("patient unexpectedly erased before erasure: %+v", patient)
	}

	// Persist a Patient snapshot so erasure snapshot deletion can be observed.
	var loaded snapshot.Result[receptiondomain.Patient]
	err := cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		loaded, loadErr = env.rt.PatientRepository().LoadSnapshotResult(ctx, tx, patientID)
		return loadErr
	})
	if err != nil {
		t.Fatalf("load patient snapshot state: %v", err)
	}
	err = cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		return env.rt.PatientRepository().SaveSnapshotState(
			ctx, tx, patientID, loaded.StreamVersion, loaded.State,
		)
	})
	if err != nil {
		t.Fatalf("save patient snapshot: %v", err)
	}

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
			CheckedInAt: timestamppb.New(time.Date(2026, 6, 1, 8, 5, 0, 0, time.UTC)),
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
			CalledAt: timestamppb.New(time.Date(2026, 6, 1, 8, 10, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	env.waitForConsultation(t, visitID, "opened")

	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitID+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      notes,
			RecordedAt: timestamppb.New(time.Date(2026, 6, 1, 8, 20, 0, 0, time.UTC)),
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
	var beforeErasure consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &beforeErasure)
	if beforeErasure.GetConsultation().GetNotes() != notes {
		t.Fatalf("consultation notes not decrypted before erasure: %+v", beforeErasure.GetConsultation())
	}

	erasePath := "/v1/reception/patients/" + patientID + "/erase"
	eraseBody := &receptioncommands.ErasePatient{
		PatientId: patientID,
		ErasedAt:  timestamppb.New(time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)),
	}
	for _, token := range []string{receptionistToken, clinicianToken} {
		resp = env.doJSON(t, http.MethodPost, erasePath, token, "", eraseBody)
		requireStatus(t, resp, http.StatusForbidden)
		discardBody(resp)
	}

	resp = env.doJSON(t, http.MethodPost, erasePath, privacyOfficerToken, "", eraseBody)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	if got := countScopeRows(t, ctx, env, "infrastructure.encryption_keys", "patient", patientID); got != 0 {
		t.Fatalf("encryption_keys count for patient = %d, want 0", got)
	}
	if got := countScopeRows(
		t, ctx, env, "infrastructure.encryption_keys_tombstones", "patient", patientID,
	); got != 1 {
		t.Fatalf("encryption_keys_tombstones count for patient = %d, want 1", got)
	}

	var snapshotCount int
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'Patient' AND stream_id = $1`,
		patientID,
	).Scan(&snapshotCount); err != nil {
		t.Fatalf("count patient snapshots: %v", err)
	}
	if snapshotCount != 0 {
		t.Fatalf("Patient snapshots count = %d, want 0", snapshotCount)
	}

	var (
		fullNameNull   bool
		emailNull      bool
		phoneNull      bool
		emailBidxNull  bool
		phoneBidxNull  bool
		erasedAtSet    bool
		patientVersion int64
	)
	if err := env.rt.Pool().QueryRow(
		ctx,
		`SELECT full_name_enc IS NULL, email_enc IS NULL, phone_enc IS NULL,
			email_bidx IS NULL, phone_bidx IS NULL, erased_at IS NOT NULL, version
		 FROM reception.patients
		 WHERE patient_id = $1::uuid`,
		patientID,
	).Scan(
		&fullNameNull,
		&emailNull,
		&phoneNull,
		&emailBidxNull,
		&phoneBidxNull,
		&erasedAtSet,
		&patientVersion,
	); err != nil {
		t.Fatalf("read scrubbed patient row: %v", err)
	}
	if !fullNameNull || !emailNull || !phoneNull || !emailBidxNull || !phoneBidxNull || !erasedAtSet {
		t.Fatalf(
			"patient row not fully scrubbed: full=%v email=%v phone=%v emailBidx=%v phoneBidx=%v erasedAt=%v",
			fullNameNull, emailNull, phoneNull, emailBidxNull, phoneBidxNull, erasedAtSet,
		)
	}
	if patientVersion != 2 {
		t.Fatalf("patient version = %d, want 2", patientVersion)
	}

	// Immediate post-erase reads must redact PII and notes.
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients/"+patientID,
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var redactedPatient receptionqueries.GetPatientByIDResponse
	decodeProtoJSON(t, resp, &redactedPatient)
	gotPatient := redactedPatient.GetPatient()
	if !gotPatient.GetErased() || gotPatient.GetErasedAt() == nil {
		t.Fatalf("expected erased patient metadata: %+v", gotPatient)
	}
	if gotPatient.GetFullName() != "" || gotPatient.GetEmail() != "" || gotPatient.GetPhone() != "" {
		t.Fatalf("erased patient PII not redacted: %+v", gotPatient)
	}

	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/consultations/"+visitID,
		clinicianToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusOK)
	var redactedConsultation consultationqueries.GetConsultationResponse
	decodeProtoJSON(t, resp, &redactedConsultation)
	if redactedConsultation.GetConsultation().GetNotes() != "" {
		t.Fatalf("consultation notes not redacted: %+v", redactedConsultation.GetConsultation())
	}

	emailQuery := url.Values{}
	emailQuery.Set("email", email)
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients?"+emailQuery.Encode(),
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)

	phoneQuery := url.Values{}
	phoneQuery.Set("phone", phone)
	resp = env.doJSON(
		t,
		http.MethodGet,
		"/v1/reception/patients?"+phoneQuery.Encode(),
		receptionistToken,
		"",
		nil,
	)
	requireStatus(t, resp, http.StatusNotFound)
	discardBody(resp)

	// Historical reception replay succeeds and redacts erasable PII.
	var (
		receptionReplayed bool
		receptionErased   bool
	)
	err = cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		events, readErr := env.rt.ReceptionStore().ReadEvents(ctx, tx, store.Cursor{}, 1000)
		if readErr != nil {
			return readErr
		}
		for i := range events {
			pe := events[i]
			if pe.StreamID != patientID {
				continue
			}
			switch pe.EventType {
			case "PatientRegistered":
				decoded, decodeErr := env.rt.ReceptionCodec().DecodeOne(ctx, tx, pe)
				if decodeErr != nil {
					return decodeErr
				}
				ev, ok := decoded.(receptioneventsv1.PatientRegistered)
				if !ok {
					return fmt.Errorf("unexpected PatientRegistered decode type %T", decoded)
				}
				if ev.FullName != "" || ev.Email != "" || ev.Phone != "" {
					return fmt.Errorf("replayed PatientRegistered not redacted: %+v", ev)
				}
				receptionReplayed = true
			case "PatientErased":
				decoded, decodeErr := env.rt.ReceptionCodec().DecodeOne(ctx, tx, pe)
				if decodeErr != nil {
					return decodeErr
				}
				ev, ok := decoded.(receptioneventsv1.PatientErased)
				if !ok || ev.PatientID != patientID || ev.ErasedAt.IsZero() {
					return fmt.Errorf("unexpected PatientErased replay: %T %+v", decoded, decoded)
				}
				receptionErased = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("replay reception history: %v", err)
	}
	if !receptionReplayed || !receptionErased {
		t.Fatalf("reception replay missing events: registered=%v erased=%v", receptionReplayed, receptionErased)
	}

	// Historical consultation replay succeeds and redacts notes.
	var consultationReplayed bool
	err = cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		events, readErr := env.rt.ConsultationStore().ReadEvents(ctx, tx, store.Cursor{}, 1000)
		if readErr != nil {
			return readErr
		}
		for i := range events {
			pe := events[i]
			if pe.StreamID != visitID {
				continue
			}
			decoded, decodeErr := env.rt.ConsultationCodec().DecodeOne(ctx, tx, pe)
			if decodeErr != nil {
				return decodeErr
			}
			switch ev := decoded.(type) {
			case consultationeventsv1.ConsultationOpened:
				if ev.PatientID != patientID || ev.ClinicID != clinicID || ev.Room != room {
					return fmt.Errorf("consultation routing fields corrupted: %+v", ev)
				}
			case consultationeventsv1.ClinicalNotesRecorded:
				if ev.Notes != "" {
					return fmt.Errorf("replayed ClinicalNotesRecorded not redacted: %+v", ev)
				}
				consultationReplayed = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("replay consultation history: %v", err)
	}
	if !consultationReplayed {
		t.Fatal("consultation replay did not decode ClinicalNotesRecorded")
	}

	// The erased patient's tombstone blocks direct key creation and rotation.
	createErr := cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		_, keyErr := env.rt.KeyStore().CreateKey(ctx, tx, "patient", patientID)
		return keyErr
	})
	if !errors.Is(createErr, encryption.ErrKeyDestroyed) {
		t.Fatalf("CreateKey on erased patient error = %v, want ErrKeyDestroyed", createErr)
	}
	rotateErr := cqrspostgres.InTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		_, keyErr := env.rt.KeyStore().RotateKey(ctx, tx, "patient", patientID)
		return keyErr
	})
	if !errors.Is(rotateErr, encryption.ErrKeyDestroyed) {
		t.Fatalf("RotateKey on erased patient error = %v, want ErrKeyDestroyed", rotateErr)
	}

	// Re-registering the same erased patient_id fails with 410 and inserts no keys.
	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId: patientID,
			FullName:  "Resurrected Patient",
			Email:     "resurrected@example.com",
			Phone:     "+15559999",
		},
	)
	requireStatus(t, resp, http.StatusGone)
	discardBody(resp)
	if got := countScopeRows(t, ctx, env, "infrastructure.encryption_keys", "patient", patientID); got != 0 {
		t.Fatalf("encryption_keys after failed re-register = %d, want 0", got)
	}

	// Checking in an erased patient fails with 410.
	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/check-ins",
		receptionistToken,
		"",
		&receptioncommands.CheckInPatient{
			ClinicId:  uuid.New().String(),
			VisitId:   uuid.New().String(),
			PatientId: patientID,
		},
	)
	requireStatus(t, resp, http.StatusGone)
	discardBody(resp)

	// Recording new clinical notes on an erased patient fails with 410 and creates no keys.
	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/consultations/"+visitID+"/notes",
		clinicianToken,
		"",
		&consultationcommands.RecordClinicalNotes{
			Notes:      "Post-erasure notes must be refused",
			RecordedAt: timestamppb.New(time.Date(2026, 6, 1, 9, 30, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusGone)
	discardBody(resp)
	if got := countScopeRows(t, ctx, env, "infrastructure.encryption_keys", "patient", patientID); got != 0 {
		t.Fatalf("encryption_keys after refused consultation notes = %d, want 0", got)
	}

	// Previously used email and phone may be registered under a new patient_id.
	newPatientID := uuid.New().String()
	resp = env.doJSON(
		t,
		http.MethodPost,
		"/v1/reception/patients",
		receptionistToken,
		"",
		&receptioncommands.RegisterPatient{
			PatientId:    newPatientID,
			FullName:     "New Patient Reusing Contact",
			Email:        email,
			Phone:        phone,
			RegisteredAt: timestamppb.New(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)),
		},
	)
	requireStatus(t, resp, http.StatusCreated)
	discardBody(resp)
	reused := env.getPatientByID(t, newPatientID)
	if reused.GetFullName() != "New Patient Reusing Contact" ||
		reused.GetEmail() != email ||
		reused.GetPhone() != phone {
		t.Fatalf("reused-contact patient mismatch: %+v", reused)
	}
}

func TestKioskTokenReusableOperationalScope(t *testing.T) {
	env := newTestEnv(t, false)
	ctx := context.Background()

	kioskID := uuid.New().String()
	issuePath := "/v1/reception/kiosks/" + kioskID + "/token"
	revokePath := "/v1/reception/kiosks/" + kioskID + "/revoke"
	getPath := "/v1/reception/kiosks/" + kioskID

	issue := func(secret string, issuedAt time.Time) {
		t.Helper()
		resp := env.doJSON(
			t,
			http.MethodPost,
			issuePath,
			receptionistToken,
			"",
			&receptioncommands.IssueKioskToken{
				KioskId:     kioskID,
				TokenSecret: secret,
				IssuedAt:    timestamppb.New(issuedAt),
			},
		)
		requireStatus(t, resp, http.StatusNoContent)
		discardBody(resp)
	}
	read := func() *receptionqueries.GetKioskSessionResponse {
		t.Helper()
		resp := env.doJSON(t, http.MethodGet, getPath, receptionistToken, "", nil)
		requireStatus(t, resp, http.StatusOK)
		var out receptionqueries.GetKioskSessionResponse
		decodeProtoJSON(t, resp, &out)
		return &out
	}

	issuedAt := time.Date(2026, 6, 2, 8, 0, 0, 0, time.UTC)
	issue("kiosk-secret-v1", issuedAt)
	first := read()
	if first.GetKioskId() != kioskID || !first.GetActive() ||
		first.GetTokenSecret() != "kiosk-secret-v1" || first.GetTokenKeyVersion() != 1 {
		t.Fatalf("unexpected first kiosk read: %+v", first)
	}
	if first.GetIssuedAt() == nil || first.GetRevokedAt() != nil {
		t.Fatalf("unexpected first kiosk timestamps: %+v", first)
	}

	issue("kiosk-secret-v2", issuedAt.Add(time.Hour))
	second := read()
	if !second.GetActive() || second.GetTokenSecret() != "kiosk-secret-v2" ||
		second.GetTokenKeyVersion() != 2 {
		t.Fatalf("unexpected rotated kiosk read: %+v", second)
	}

	revokedAt := issuedAt.Add(2 * time.Hour)
	resp := env.doJSON(
		t,
		http.MethodPost,
		revokePath,
		receptionistToken,
		"",
		&receptioncommands.RevokeKioskToken{
			KioskId:   kioskID,
			RevokedAt: timestamppb.New(revokedAt),
		},
	)
	requireStatus(t, resp, http.StatusNoContent)
	discardBody(resp)

	revoked := read()
	if revoked.GetActive() || revoked.GetTokenSecret() != "" || revoked.GetRevokedAt() == nil {
		t.Fatalf("unexpected revoked kiosk read: %+v", revoked)
	}
	if got := countScopeRows(t, ctx, env, "infrastructure.encryption_keys", "kiosk_token", kioskID); got != 0 {
		t.Fatalf("encryption_keys count for kiosk = %d, want 0", got)
	}
	if got := countScopeRows(
		t, ctx, env, "infrastructure.encryption_keys_tombstones", "kiosk_token", kioskID,
	); got != 0 {
		t.Fatalf("encryption_keys_tombstones count for kiosk = %d, want 0", got)
	}

	// Historical replay must fail fast because the rotatable token DEK is gone.
	var replayErr error
	err := cqrspostgres.InReadTx(ctx, env.rt.Pool(), func(ctx context.Context, tx pgx.Tx) error {
		events, readErr := env.rt.ReceptionStore().ReadEvents(ctx, tx, store.Cursor{}, 1000)
		if readErr != nil {
			return readErr
		}
		for i := range events {
			pe := events[i]
			if pe.StreamID != kioskID || pe.EventType != "KioskTokenIssued" {
				continue
			}
			_, decodeErr := env.rt.ReceptionCodec().DecodeOne(ctx, tx, pe)
			replayErr = decodeErr
			if decodeErr != nil {
				return nil
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read kiosk history: %v", err)
	}
	if replayErr == nil {
		t.Fatal("expected KioskTokenIssued replay to fail fast after DEK deletion")
	}
	if !errors.Is(replayErr, encryption.ErrKeyNotFound) {
		t.Fatalf("replay error = %v, want encryption.ErrKeyNotFound", replayErr)
	}

	// The same kiosk_id can be reissued with a fresh DEK and decrypts cleanly.
	issue("kiosk-secret-v3", issuedAt.Add(3*time.Hour))
	reissued := read()
	if !reissued.GetActive() || reissued.GetTokenSecret() != "kiosk-secret-v3" ||
		reissued.GetTokenKeyVersion() != 1 {
		t.Fatalf("unexpected reissued kiosk read: %+v", reissued)
	}
	if got := countScopeRows(t, ctx, env, "infrastructure.encryption_keys", "kiosk_token", kioskID); got != 1 {
		t.Fatalf("encryption_keys count after reissue = %d, want 1", got)
	}
}
