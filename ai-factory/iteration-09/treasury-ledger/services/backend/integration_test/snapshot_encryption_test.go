//go:build integration

package integration_test

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/http"
	"testing"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"

	domain "example.com/treasury-ledger/internal/component/transfers/domain"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
)

type snapshotTestDeps struct {
	keyStore     *encryptionpostgres.Store
	rawStore     *storepostgres.Store
	codec        *transferpersistence.EventCodec
	transformers []snapshot.PayloadTransformer
}

func newSnapshotTestDeps(t *testing.T) *snapshotTestDeps {
	t.Helper()
	rawKEK, err := base64.StdEncoding.DecodeString(testKEK)
	if err != nil {
		t.Fatalf("decode test KEK: %v", err)
	}
	baseKeyring, err := local.NewKeyringFromMap(map[string][]byte{"local-v1": rawKEK}, "local-v1")
	if err != nil {
		t.Fatalf("create local keyring: %v", err)
	}
	keyring, err := kek.NewCachingKeyring(baseKeyring, kek.CacheConfig{TTL: time.Minute, MaxEntries: 100})
	if err != nil {
		t.Fatalf("create caching keyring: %v", err)
	}
	t.Cleanup(keyring.Close)
	env := envelope.New(keyring, aesgcm.New())
	keyStore := encryptionpostgres.NewStore(env, encryptionpostgres.Config{Schema: "transfers", Table: "encryption_keys"})
	codec, err := transferpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		t.Fatalf("create transfer event codec: %v", err)
	}
	rawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "transfers.events",
		StreamHeadsTable: "transfers.stream_heads",
	})
	return &snapshotTestDeps{
		keyStore:     keyStore,
		rawStore:     rawStore,
		codec:        codec,
		transformers: transferpersistence.NewTransferSnapshotTransformers(keyStore, env),
	}
}

func (d *snapshotTestDeps) repository(failOnCorrupt bool) (*snapshot.Repository[domain.Transfer], error) {
	snapshotStore := snapshotpostgres.NewStore(&snapshotpostgres.StoreConfig{
		SnapshotsTable: "transfers.snapshots",
	})
	return snapshot.NewRepository[domain.Transfer](d.rawStore, snapshotStore, snapshot.RepositoryConfig[domain.Transfer]{
		StreamType:    transferpersistence.StreamTypeTransfer,
		SchemaVersion: transferpersistence.SnapshotSchemaVersionTransfer,
		Codec:         snapshot.JSON[domain.Transfer](),
		Initializer:   domain.InitialTransfer,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.Transfer, events []store.PersistedEvent) (domain.Transfer, error) {
			decoded, err := d.codec.Decode(ctx, tx, events)
			if err != nil {
				return state, err
			}
			for _, event := range decoded {
				state = domain.EvolveTransfer(state, event)
			}
			return state, nil
		},
		Version:               func(state domain.Transfer) int64 { return state.Version },
		Transformers:          d.transformers,
		FailOnCorruptSnapshot: failOnCorrupt,
	})
}

func loadTransferSnapshot(ctx context.Context, pool cqrspostgres.TxBeginner, repo *snapshot.Repository[domain.Transfer], transferID string) (snapshot.Result[domain.Transfer], error) {
	var result snapshot.Result[domain.Transfer]
	err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		var loadErr error
		result, loadErr = repo.Load(ctx, tx, transferID)
		return loadErr
	})
	return result, err
}

func TestTransferSnapshotDecryptionRotationAndCorruption(t *testing.T) {
	env := startTestEnv(t, nil)
	status, created, body := env.createTransfer(customerAToken, 9900)
	if status != http.StatusCreated {
		t.Fatalf("create transfer status = %d body=%s", status, body)
	}
	occurredAt := time.Now().UTC().Truncate(time.Second)
	status, body = env.postWebhook(created.TransferID, "evt-processing", "transfer.processing", "prov-ref", "", occurredAt, validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("processing webhook status = %d body=%s", status, body)
	}
	status, body = env.postWebhook(created.TransferID, "evt-settled", "transfer.settled", "prov-ref", "", occurredAt.Add(time.Minute), validSigner(webhookSecret))
	if status != http.StatusOK {
		t.Fatalf("settled webhook status = %d body=%s", status, body)
	}
	waitFor(t, 15*time.Second, "ledger posting before snapshot checks", func() bool {
		code, _, _ := env.getLedgerPosting(ledgerToken, created.TransferID)
		return code == http.StatusOK
	})

	deps := newSnapshotTestDeps(t)
	repo, err := deps.repository(false)
	if err != nil {
		t.Fatalf("create snapshot repository: %v", err)
	}
	loaded, err := loadTransferSnapshot(env.ctx, env.pool, repo, created.TransferID)
	if err != nil {
		t.Fatalf("load persisted transfer snapshot: %v", err)
	}
	if !loaded.SnapshotHit || loaded.SnapshotVersion != 2 || loaded.EventsReplayed != 1 || loaded.StreamVersion != 3 {
		t.Fatalf("snapshot load = hit:%t snapshot_version:%d replayed:%d stream_version:%d, want true/2/1/3",
			loaded.SnapshotHit, loaded.SnapshotVersion, loaded.EventsReplayed, loaded.StreamVersion)
	}
	if loaded.State.Status != domain.StatusSettled ||
		loaded.State.SourceAccountNumber != "000123456789" ||
		loaded.State.DestinationAccountNumber != "987654321000" {
		t.Fatalf("snapshot state did not decrypt expected transfer: %+v", loaded.State)
	}

	rotated, err := deps.keyStore.RotateKey(env.ctx, env.pool, transferpersistence.EncryptionScope, created.TransferID)
	if err != nil {
		t.Fatalf("rotate transfer data-encryption key: %v", err)
	}
	if rotated.KeyVersion != 2 {
		t.Fatalf("rotated key version = %d, want 2", rotated.KeyVersion)
	}
	oldSnapshotLoaded, err := loadTransferSnapshot(env.ctx, env.pool, repo, created.TransferID)
	if err != nil {
		t.Fatalf("load old-key snapshot after rotation: %v", err)
	}
	if !oldSnapshotLoaded.SnapshotHit || oldSnapshotLoaded.SnapshotVersion != 2 || oldSnapshotLoaded.State.Status != domain.StatusSettled {
		t.Fatalf("old-key snapshot unreadable after rotation: %+v", oldSnapshotLoaded)
	}

	if err := cqrspostgres.InTx(env.ctx, env.pool, func(ctx context.Context, tx pgx.Tx) error {
		return repo.Save(ctx, tx, created.TransferID, 3, oldSnapshotLoaded.State)
	}); err != nil {
		t.Fatalf("save rotated snapshot: %v", err)
	}
	var rotatedPayload []byte
	if err := env.pool.QueryRow(env.ctx, `
		SELECT payload FROM transfers.snapshots
		WHERE stream_type = 'Transfer' AND stream_id = $1 AND schema_version = 1
	`, created.TransferID).Scan(&rotatedPayload); err != nil {
		t.Fatalf("select rotated snapshot payload: %v", err)
	}
	var rotatedKeyVersion uint32
	if len(rotatedPayload) >= 4 {
		rotatedKeyVersion = binary.BigEndian.Uint32(rotatedPayload[:4])
	}
	if len(rotatedPayload) < 5 || rotatedKeyVersion != 2 {
		t.Fatalf("rotated snapshot key version prefix = %d (len %d), want 2", rotatedKeyVersion, len(rotatedPayload))
	}
	rotatedLoaded, err := loadTransferSnapshot(env.ctx, env.pool, repo, created.TransferID)
	if err != nil {
		t.Fatalf("load rotated snapshot: %v", err)
	}
	if !rotatedLoaded.SnapshotHit || rotatedLoaded.SnapshotVersion != 3 || rotatedLoaded.EventsReplayed != 0 || rotatedLoaded.State.Version != 3 {
		t.Fatalf("rotated snapshot load = hit:%t snapshot_version:%d replayed:%d state_version:%d, want true/3/0/3",
			rotatedLoaded.SnapshotHit, rotatedLoaded.SnapshotVersion, rotatedLoaded.EventsReplayed, rotatedLoaded.State.Version)
	}

	corruptPayload := []byte{0, 0, 0, 1, 0xff}
	if _, err := env.pool.Exec(env.ctx, `
		UPDATE transfers.snapshots
		SET payload = $1
		WHERE stream_type = 'Transfer' AND stream_id = $2 AND schema_version = 1
	`, corruptPayload, created.TransferID); err != nil {
		t.Fatalf("corrupt persisted snapshot: %v", err)
	}
	fallbackLoaded, err := loadTransferSnapshot(env.ctx, env.pool, repo, created.TransferID)
	if err != nil {
		t.Fatalf("load corrupt snapshot with fallback: %v", err)
	}
	if fallbackLoaded.SnapshotHit || fallbackLoaded.SnapshotVersion != 0 || fallbackLoaded.EventsReplayed != 3 ||
		fallbackLoaded.StreamVersion != 3 || fallbackLoaded.State.Status != domain.StatusSettled ||
		fallbackLoaded.State.SourceAccountNumber != "000123456789" {
		t.Fatalf("corrupt snapshot fallback = hit:%t snapshot_version:%d replayed:%d stream_version:%d state:%+v",
			fallbackLoaded.SnapshotHit, fallbackLoaded.SnapshotVersion, fallbackLoaded.EventsReplayed, fallbackLoaded.StreamVersion, fallbackLoaded.State)
	}

	strictRepo, err := deps.repository(true)
	if err != nil {
		t.Fatalf("create strict snapshot repository: %v", err)
	}
	if _, err := loadTransferSnapshot(env.ctx, env.pool, strictRepo, created.TransferID); !errors.Is(err, snapshot.ErrCorruptSnapshot) {
		t.Fatalf("strict corrupt snapshot error = %v, want snapshot.ErrCorruptSnapshot", err)
	}
}
