package persistence

import (
	"eventsalsa.dev/encryption/hash"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// BlindIndexer computes canonicalized, nullable HMAC-SHA256 blind indexes for patient contact fields.
type BlindIndexer struct {
	hasher *hash.HMACHasher
}

// NewBlindIndexer constructs a BlindIndexer backed by a dedicated HMACHasher secret.
func NewBlindIndexer(hasher *hash.HMACHasher) *BlindIndexer {
	return &BlindIndexer{hasher: hasher}
}

// PhoneHash canonicalizes raw phone input and returns nil (SQL NULL) when empty.
func (b *BlindIndexer) PhoneHash(raw string) *string {
	canon := domain.NormalizePhone(raw)
	if canon == "" {
		return nil
	}
	digest := b.hasher.Hash(canon)
	return &digest
}

// EmailHash canonicalizes raw email input and returns nil (SQL NULL) when empty.
func (b *BlindIndexer) EmailHash(raw *string) *string {
	if raw == nil {
		return nil
	}
	canon := domain.NormalizeEmail(*raw)
	if canon == "" {
		return nil
	}
	digest := b.hasher.Hash(canon)
	return &digest
}
