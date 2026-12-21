//go:build integration

package integration_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"

	receptionpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	receptionprojections "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/projections"
)

func TestPatientDirectoryReplayAfterErasure(t *testing.T) {
	ctx := context.Background()
	patientID := newID("replay-dir")
	secretName := "Replay Directory Secret"
	firstPhone := "+1555" + newID("replay-phone-one")
	secondPhone := "+1555" + newID("replay-phone-two")

	registerPatientOK(t, patientID, secretName, firstPhone)
	expectStatus(t, updateContact(t, "", patientID, secondPhone), http.StatusNoContent)
	expectStatus(t, erasePatient(t, "", patientID), http.StatusNoContent)

	events := loadPersistedEvents(t, "reception", "patient", patientID)
	if len(events) < 3 {
		t.Fatalf("persisted patient event count = %d, want at least 3", len(events))
	}
	keyStore, env := testCrypto(t)
	codec, err := receptionpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		t.Fatalf("reception event codec: %v", err)
	}
	snapshots := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("reception.snapshots"),
	))
	hasher := hash.NewHMACHasher(testConfig.PhoneBlindIndexSecret)
	projection := receptionprojections.NewPatientDirectory(codec, keyStore, hasher, snapshots, "patient")

	err = cqrspostgres.InTx(ctx, testPool, func(txCtx context.Context, tx pgx.Tx) error {
		if _, deleteErr := tx.Exec(txCtx, `DELETE FROM reception.patient_directory WHERE patient_id = $1`, patientID); deleteErr != nil {
			return deleteErr
		}
		for _, event := range events {
			if handleErr := projection.Handle(txCtx, tx, event); handleErr != nil {
				return handleErr
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("replay patient_directory from events: %v", err)
	}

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
		t.Fatalf("query replayed patient_directory row: %v", err)
	}
	if fullName != "" || contactPhone != "" || !phoneBidxNull || !erased || erasedAt == "" {
		t.Fatalf("replayed patient_directory row leaked or lost erasure: name=%q phone=%q bidxNull=%v erased=%v erasedAt=%q",
			fullName, contactPhone, phoneBidxNull, erased, erasedAt)
	}
}
