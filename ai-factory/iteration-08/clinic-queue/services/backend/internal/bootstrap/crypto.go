package bootstrap

import (
	"fmt"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"

	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
)

type cryptoRuntime struct {
	cachingKeyring   *kek.CachingKeyring
	transitCaching   *kek.CachingKeyring
	receptionKeys    *receptionpersistence.Keys
	consultationKeys *consultationpersistence.Keys
	transitEnvelope  *envelope.Envelope
	hasher           hash.Hasher
}

func newCryptoRuntime(cfg Config) (*cryptoRuntime, error) {
	dataKeyring, err := buildKeyring(cfg.DataKEKActiveID, cfg.DataKEKs)
	if err != nil {
		return nil, fmt.Errorf("build data keyring: %w", err)
	}
	dataCaching, err := kek.NewCachingKeyring(dataKeyring, kek.CacheConfig{TTL: 30 * time.Second, MaxEntries: 1024})
	if err != nil {
		return nil, fmt.Errorf("wrap data keyring cache: %w", err)
	}
	dataEnvelope := envelope.New(dataCaching, aesgcm.New())

	transitKeyring, err := buildKeyring(cfg.TransitKEKActiveID, cfg.TransitKEKs)
	if err != nil {
		return nil, fmt.Errorf("build transit keyring: %w", err)
	}
	transitCaching, err := kek.NewCachingKeyring(transitKeyring, kek.CacheConfig{TTL: 30 * time.Second, MaxEntries: 512})
	if err != nil {
		return nil, fmt.Errorf("wrap transit keyring cache: %w", err)
	}
	transitEnvelope := envelope.New(transitCaching, aesgcm.New())

	keyStore := encpostgres.NewStore(dataEnvelope, encpostgres.DefaultConfig())
	return &cryptoRuntime{
		cachingKeyring:   dataCaching,
		transitCaching:   transitCaching,
		receptionKeys:    &receptionpersistence.Keys{Store: keyStore, Envelope: dataEnvelope},
		consultationKeys: &consultationpersistence.Keys{Store: keyStore, Envelope: dataEnvelope},
		transitEnvelope:  transitEnvelope,
		hasher:           hash.NewHMACHasher([]byte(cfg.HMACSecret)),
	}, nil
}

func buildKeyring(activeID string, keys map[string][]byte) (kek.Keyring, error) {
	wrappers := make([]kek.Wrapper, 0, len(keys))
	for id, rawKey := range keys {
		wrapper, err := local.NewWrapper(id, rawKey)
		if err != nil {
			return nil, err
		}
		wrappers = append(wrappers, wrapper)
	}
	return kek.NewKeyring(activeID, wrappers...)
}

func (c *cryptoRuntime) Close() {
	c.cachingKeyring.Close()
	c.transitCaching.Close()
}
