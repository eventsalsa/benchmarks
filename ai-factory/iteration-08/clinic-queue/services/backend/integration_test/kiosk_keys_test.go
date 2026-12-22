//go:build integration

package integration_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"uuid"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	receptionevents "clinic-queue/backend/internal/component/reception/domain/events/v1"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
)

func TestKioskTokenDeleteKeysAllowsReProvisioning(t *testing.T) {
	rt := newTestRuntime(t)
	kioskID := "kiosk-" + uuid.New().String()
	ctx := context.Background()
	snapshotRepos, err := receptionpersistence.NewSnapshotRepositories(
		rt.receptionEventStore,
		rt.receptionSnapshotStore,
		rt.crypto.receptionKeys,
	)
	if err != nil {
		t.Fatalf("new snapshot repositories: %v", err)
	}

	rt.mustRequest(ctx, http.MethodPost, "/kiosk-tokens/"+kioskID, tokenAdmin,
		`{"token":"kiosk-secret-1"}`, http.StatusNoContent)
	assertKeyRows(t, rt, receptionpersistence.KioskKeyScope, kioskID, 1)
	if destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.KioskKeyScope, kioskID); err != nil || destroyed {
		t.Fatalf("kiosk key should be active: destroyed=%v err=%v", destroyed, err)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'kiosk_token' AND stream_id = $1`,
		kioskID,
	); got != 1 {
		t.Fatalf("kiosk snapshot count after issue = %d, want 1", got)
	}

	rt.mustRequest(ctx, http.MethodPost, "/kiosk-tokens/"+kioskID+"/rotate", tokenAdmin,
		`{"token":"kiosk-secret-2"}`, http.StatusNoContent)
	assertKeyRows(t, rt, receptionpersistence.KioskKeyScope, kioskID, 2)
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys
		 WHERE scope = $1 AND scope_id = $2 AND revoked_at IS NULL AND key_version = 2`,
		receptionpersistence.KioskKeyScope, kioskID,
	); got != 1 {
		t.Fatalf("active rotated kiosk key row count = %d, want 1", got)
	}

	rotatedEvents := readReceptionStream(t, rt, "kiosk_token", kioskID)
	decoded, err := decodeReceptionEvents(t, rt, rotatedEvents)
	if err != nil {
		t.Fatalf("decode kiosk events before purge: %v", err)
	}
	if len(decoded) != 2 {
		t.Fatalf("decoded kiosk event count = %d, want 2", len(decoded))
	}
	issued, ok := decoded[0].(receptionevents.KioskTokenIssued)
	if !ok || issued.Token != "kiosk-secret-1" {
		t.Fatalf("unexpected first kiosk event: %#v", decoded[0])
	}
	rotated, ok := decoded[1].(receptionevents.KioskTokenRotated)
	if !ok || rotated.Token != "kiosk-secret-2" {
		t.Fatalf("unexpected second kiosk event: %#v", decoded[1])
	}

	rt.mustRequest(ctx, http.MethodDelete, "/kiosk-tokens/"+kioskID, tokenAdmin, "", http.StatusNoContent)
	assertKeyRows(t, rt, receptionpersistence.KioskKeyScope, kioskID, 0)
	destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.KioskKeyScope, kioskID)
	if err != nil {
		t.Fatalf("IsDestroyed kiosk key after purge: %v", err)
	}
	if destroyed {
		t.Fatal("PurgeKioskToken must use DeleteKeys without writing an erasure tombstone")
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys_tombstones WHERE scope = $1 AND scope_id = $2`,
		receptionpersistence.KioskKeyScope, kioskID,
	); got != 0 {
		t.Fatalf("unexpected kiosk tombstone row after purge")
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'kiosk_token' AND stream_id = $1`,
		kioskID,
	); got != 1 {
		t.Fatalf("kiosk snapshot count after purge = %d, want 1 redacted snapshot", got)
	}
	purgedToken, purgedActive, purged := loadKioskSnapshot(t, rt, snapshotRepos, kioskID)
	if purgedToken != "" || purgedActive || !purged {
		t.Fatalf("kiosk snapshot after purge not redacted: token=%q active=%v purged=%v", purgedToken, purgedActive, purged)
	}
	if _, err := decodeReceptionEvents(t, rt, rotatedEvents[:1]); err == nil {
		t.Fatal("expected kiosk issued event to be undecryptable after DeleteKeys")
	}

	rt.mustRequest(ctx, http.MethodPost, "/kiosk-tokens/"+kioskID, tokenAdmin,
		`{"token":"kiosk-secret-reprovisioned"}`, http.StatusNoContent)
	assertKeyRows(t, rt, receptionpersistence.KioskKeyScope, kioskID, 1)
	destroyed, err = rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.KioskKeyScope, kioskID)
	if err != nil || destroyed {
		t.Fatalf("re-provisioned kiosk key should not be destroyed: destroyed=%v err=%v", destroyed, err)
	}
	if got := rt.queryInt(
		`SELECT COUNT(*) FROM reception.snapshots WHERE stream_type = 'kiosk_token' AND stream_id = $1`,
		kioskID,
	); got != 1 {
		t.Fatalf("kiosk snapshot count after re-provisioning = %d, want 1", got)
	}
	reissuedToken, reissuedActive, reissuedPurged := loadKioskSnapshot(t, rt, snapshotRepos, kioskID)
	if reissuedToken != "kiosk-secret-reprovisioned" || !reissuedActive || reissuedPurged {
		t.Fatalf("kiosk snapshot after re-provisioning: token=%q active=%v purged=%v", reissuedToken, reissuedActive, reissuedPurged)
	}
	reissuedEvents := readReceptionStream(t, rt, "kiosk_token", kioskID)
	last := reissuedEvents[len(reissuedEvents)-1]
	reissuedDecoded, err := decodeReceptionEvents(t, rt, []store.PersistedEvent{last})
	if err != nil {
		t.Fatalf("decode re-provisioned kiosk event: %v", err)
	}
	if len(reissuedDecoded) != 1 {
		t.Fatalf("decoded re-provisioned event count = %d, want 1", len(reissuedDecoded))
	}
	reissued, ok := reissuedDecoded[0].(receptionevents.KioskTokenIssued)
	if !ok || reissued.Token != "kiosk-secret-reprovisioned" {
		t.Fatalf("unexpected re-provisioned kiosk event: %#v", reissuedDecoded[0])
	}
}

func TestDeleteKeysContrastsWithDestroyKeys(t *testing.T) {
	rt := newTestRuntime(t)
	ctx := context.Background()

	reusableID := "reuse-" + uuid.New().String()
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rt.crypto.keyStore.CreateKey(ctx, tx, receptionpersistence.KioskKeyScope, reusableID)
		return err
	}); err != nil {
		t.Fatalf("CreateKey reusable: %v", err)
	}
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		return rt.crypto.keyStore.DeleteKeys(ctx, tx, receptionpersistence.KioskKeyScope, reusableID)
	}); err != nil {
		t.Fatalf("DeleteKeys reusable: %v", err)
	}
	destroyed, err := rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.KioskKeyScope, reusableID)
	if err != nil || destroyed {
		t.Fatalf("DeleteKeys must not create a tombstone: destroyed=%v err=%v", destroyed, err)
	}
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rt.crypto.keyStore.CreateKey(ctx, tx, receptionpersistence.KioskKeyScope, reusableID)
		return err
	}); err != nil {
		t.Fatalf("CreateKey after DeleteKeys must succeed: %v", err)
	}

	destroyedID := "destroy-" + uuid.New().String()
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rt.crypto.keyStore.CreateKey(ctx, tx, receptionpersistence.PatientKeyScope, destroyedID)
		return err
	}); err != nil {
		t.Fatalf("CreateKey destructible: %v", err)
	}
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		return rt.crypto.keyStore.DestroyKeys(ctx, tx, receptionpersistence.PatientKeyScope, destroyedID)
	}); err != nil {
		t.Fatalf("DestroyKeys: %v", err)
	}
	destroyed, err = rt.crypto.keyStore.IsDestroyed(ctx, rt.pool, receptionpersistence.PatientKeyScope, destroyedID)
	if err != nil || !destroyed {
		t.Fatalf("DestroyKeys must write a tombstone: destroyed=%v err=%v", destroyed, err)
	}
	assertKeyRows(t, rt, receptionpersistence.PatientKeyScope, destroyedID, 0)
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		return rt.crypto.keyStore.DeleteKeys(ctx, tx, receptionpersistence.PatientKeyScope, destroyedID)
	}); err != nil {
		t.Fatalf("DeleteKeys after DestroyKeys: %v", err)
	}
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rt.crypto.keyStore.CreateKey(ctx, tx, receptionpersistence.PatientKeyScope, destroyedID)
		return err
	}); !errors.Is(err, encryption.ErrKeyDestroyed) {
		t.Fatalf("CreateKey after DestroyKeys: got %v, want ErrKeyDestroyed", err)
	}
	if err := inTestTx(ctx, rt, func(ctx context.Context, tx pgx.Tx) error {
		_, err := rt.crypto.keyStore.RotateKey(ctx, tx, receptionpersistence.PatientKeyScope, destroyedID)
		return err
	}); !errors.Is(err, encryption.ErrKeyDestroyed) {
		t.Fatalf("RotateKey after DestroyKeys: got %v, want ErrKeyDestroyed", err)
	}
}

func inTestTx(ctx context.Context, rt *testRuntime, fn func(context.Context, pgx.Tx) error) error {
	return eventsalsaenc.InTx(ctx, rt.pool, fn)
}

func loadKioskSnapshot(
	t *testing.T,
	rt *testRuntime,
	repos *receptionpersistence.SnapshotRepositories,
	kioskID string,
) (token string, active, purged bool) {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin snapshot load tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	loaded, err := repos.KioskTokens.Load(ctx, tx, kioskID)
	if err != nil {
		t.Fatalf("load kiosk snapshot: %v", err)
	}
	return loaded.State.Token, loaded.State.Active, loaded.State.Purged
}

func readReceptionStream(t *testing.T, rt *testRuntime, streamType, streamID string) []store.PersistedEvent {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin read tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	stream, err := rt.receptionEventStore.ReadStream(ctx, tx, streamType, streamID, nil, nil)
	if err != nil {
		t.Fatalf("read stream %s/%s: %v", streamType, streamID, err)
	}
	return stream.Events
}

func decodeReceptionEvents(
	t *testing.T,
	rt *testRuntime,
	events []store.PersistedEvent,
) ([]receptionevents.Event, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := rt.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin decode tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return rt.receptionEventCodec.Decode(ctx, tx, events)
}

func assertKeyRows(t *testing.T, rt *testRuntime, scope, scopeID string, want int) {
	t.Helper()
	got := rt.queryInt(
		`SELECT COUNT(*) FROM infrastructure.encryption_keys WHERE scope = $1 AND scope_id = $2`,
		scope, scopeID,
	)
	if got != want {
		t.Fatalf("encryption key row count for %s/%s = %d, want %d", scope, scopeID, got, want)
	}
}
