package persistence

import (
	"strings"

	"eventsalsa.dev/encryption/hash"
)

// IdempotencyKeyBlindIndex computes the canonicalized keyed HMAC blind index
// for a transfer idempotency key. Returns nil on empty input so callers store
// SQL NULL rather than HMAC("").
func IdempotencyKeyBlindIndex(hasher *hash.HMACHasher, key string) *string {
	canon := strings.TrimSpace(key)
	if canon == "" {
		return nil
	}
	digest := hasher.Hash(canon)
	return &digest
}
