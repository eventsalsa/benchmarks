//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"

	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
	"clinic-queue/backend/migrations"
)

func resetTestDatabase(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	statements := []string{
		`DROP SCHEMA IF EXISTS reception CASCADE`,
		`DROP SCHEMA IF EXISTS consultation CASCADE`,
		`DROP SCHEMA IF EXISTS infrastructure CASCADE`,
		`DROP TABLE IF EXISTS outbox_messages CASCADE`,
		`DROP TABLE IF EXISTS outbox_offsets CASCADE`,
	}
	for _, statement := range statements {
		if _, err := testPool.Exec(ctx, statement); err != nil {
			t.Fatalf("reset database (%s): %v", statement, err)
		}
	}
	if err := migrations.Apply(ctx, testPool); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
}

type testCrypto struct {
	cachingKeyring   *kek.CachingKeyring
	transitCaching   *kek.CachingKeyring
	receptionKeys    *receptionpersistence.Keys
	consultationKeys *consultationpersistence.Keys
	transitEnvelope  *envelope.Envelope
	hasher           hash.Hasher
	keyStore         *encpostgres.Store
}

func (c *testCrypto) Close() {
	c.cachingKeyring.Close()
	c.transitCaching.Close()
}

func newTestCrypto() (*testCrypto, error) {
	dataKeyring, err := newTestKeyring(testDataKEKID, testDataKEKID, bytes.Repeat([]byte{0x31}, 32))
	if err != nil {
		return nil, err
	}
	dataCaching, err := kek.NewCachingKeyring(dataKeyring, kek.CacheConfig{TTL: 30 * time.Second, MaxEntries: 1024})
	if err != nil {
		return nil, err
	}
	dataEnvelope := envelope.New(dataCaching, aesgcm.New())

	transitKeyring, err := newTestKeyring(testTransitKEKID, testTransitKEKID, bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		dataCaching.Close()
		return nil, err
	}
	transitCaching, err := kek.NewCachingKeyring(transitKeyring, kek.CacheConfig{TTL: 30 * time.Second, MaxEntries: 512})
	if err != nil {
		dataCaching.Close()
		return nil, err
	}
	transitEnvelope := envelope.New(transitCaching, aesgcm.New())
	keyStore := encpostgres.NewStore(dataEnvelope, encpostgres.DefaultConfig())
	return &testCrypto{
		cachingKeyring:   dataCaching,
		transitCaching:   transitCaching,
		receptionKeys:    &receptionpersistence.Keys{Store: keyStore, Envelope: dataEnvelope},
		consultationKeys: &consultationpersistence.Keys{Store: keyStore, Envelope: dataEnvelope},
		transitEnvelope:  transitEnvelope,
		hasher:           hash.NewHMACHasher([]byte("integration-hmac-secret")),
		keyStore:         keyStore,
	}, nil
}

func newTestKeyring(activeID, keyID string, raw []byte) (kek.Keyring, error) {
	wrapper, err := local.NewWrapper(keyID, raw)
	if err != nil {
		return nil, err
	}
	return kek.NewKeyring(activeID, wrapper)
}
