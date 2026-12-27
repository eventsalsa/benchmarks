package bootstrap

import (
	"fmt"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/config"
)

// EncryptionBundle holds the shared CachingKeyring, AES-256-GCM envelope engine,
// blind-index hasher, and per-BC PostgreSQL keystores.
type EncryptionBundle struct {
	CachingKeyring      *kek.CachingKeyring
	Envelope            *envelope.Envelope
	BlindIndexer        *hash.HMACHasher
	ReceptionKeys       *encpostgres.Store
	ConsultationsKeys   *encpostgres.Store
	KioskCredentialHash []byte
}

// NewEncryptionBundle builds envelope encryption primitives strictly from runtime config.
func NewEncryptionBundle(cfg config.ServerConfig) (*EncryptionBundle, error) {
	ringMap, err := cfg.ParseKEKRing()
	if err != nil {
		return nil, err
	}
	bidxKey, err := cfg.ParseBlindIndexKey()
	if err != nil {
		return nil, err
	}
	kioskHashKey, err := cfg.ParseKioskCredentialHashKey()
	if err != nil {
		return nil, err
	}

	rawRing, err := local.NewKeyringFromMap(ringMap, cfg.CurrentKEKID)
	if err != nil {
		return nil, fmt.Errorf("create local KEK keyring: %w", err)
	}
	cachingRing, err := kek.NewCachingKeyring(rawRing, kek.CacheConfig{
		TTL:        cfg.KEKCacheTTL,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}

	env := envelope.New(cachingRing, aesgcm.New())
	hasher, err := hash.NewHMACHasher(bidxKey)
	if err != nil {
		return nil, fmt.Errorf("create HMAC blind-index hasher: %w", err)
	}

	recStore := encpostgres.NewStore(env, encpostgres.Config{Schema: "reception", Table: "encryption_keys"})
	conStore := encpostgres.NewStore(env, encpostgres.Config{Schema: "consultations", Table: "encryption_keys"})

	return &EncryptionBundle{
		CachingKeyring:      cachingRing,
		Envelope:            env,
		BlindIndexer:        hasher,
		ReceptionKeys:       recStore,
		ConsultationsKeys:   conStore,
		KioskCredentialHash: kioskHashKey,
	}, nil
}
