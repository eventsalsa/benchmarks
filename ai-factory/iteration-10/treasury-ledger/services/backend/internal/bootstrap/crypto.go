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

	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

type CryptoBundle struct {
	CachingKeyring *kek.CachingKeyring
	Envelope       *envelope.Envelope
	KeyStore       *encpostgres.Store
	BlindHasher    *hash.HMACHasher
	CustomCodec    *transferpersist.Codec[transferpersist.CryptoDep]
	RedactedCodec  *transferpersist.Codec[struct{}]
}

func NewCryptoBundle(kekID string, kekKey, blindSecret []byte) (*CryptoBundle, error) {
	wrapper, err := local.NewWrapper(kekID, kekKey)
	if err != nil {
		return nil, fmt.Errorf("create local KEK wrapper: %w", err)
	}
	ring, err := kek.NewKeyring(kekID, wrapper)
	if err != nil {
		return nil, fmt.Errorf("create KEK keyring: %w", err)
	}
	cachedRing, err := kek.NewCachingKeyring(ring, kek.CacheConfig{
		TTL:        5 * time.Minute,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	env := envelope.New(cachedRing, aesgcm.New())
	keyStore := encpostgres.NewStore(env, encpostgres.DefaultConfig())

	bidx, err := transferpersist.NewBlindIndexHasher(blindSecret)
	if err != nil {
		return nil, fmt.Errorf("create blind index hasher: %w", err)
	}
	customCodec, err := transferpersist.NewTransferCustomCodec()
	if err != nil {
		return nil, fmt.Errorf("create transfer custom codec: %w", err)
	}
	redactedCodec, err := transferpersist.NewRedactedTransferCodec()
	if err != nil {
		return nil, fmt.Errorf("create redacted transfer codec: %w", err)
	}

	return &CryptoBundle{
		CachingKeyring: cachedRing,
		Envelope:       env,
		KeyStore:       keyStore,
		BlindHasher:    bidx,
		CustomCodec:    customCodec,
		RedactedCodec:  redactedCodec,
	}, nil
}
