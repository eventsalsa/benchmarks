// Package bootstrap composes the treasury-ledger bounded contexts, buses,
// persistence adapters, messaging, and background workers using Uber fx.
package bootstrap

import (
	"fmt"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek/local"

	"github.com/example/treasury-ledger/services/backend/internal/config"
)

// NewEnvelope builds the envelope encryption engine from validated KEK config.
func NewEnvelope(cfg config.KEKConfig) (*envelope.Envelope, error) {
	c := aesgcm.New()
	keyring, err := local.NewKeyringFromMap(cfg.Keys, cfg.ActiveKeyID, local.WithCipher(c))
	if err != nil {
		return nil, fmt.Errorf("init local KEK keyring: %w", err)
	}
	return envelope.New(keyring, c), nil
}

// NewBlindIndexHasher constructs the keyed HMAC blind-index hasher.
func NewBlindIndexHasher(secret []byte) (*hash.HMACHasher, error) {
	h, err := hash.NewHMACHasher(secret)
	if err != nil {
		return nil, fmt.Errorf("init blind index hasher: %w", err)
	}
	return h, nil
}
