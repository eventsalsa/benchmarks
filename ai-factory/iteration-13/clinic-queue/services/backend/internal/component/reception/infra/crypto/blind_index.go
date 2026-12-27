package crypto

import (
	"eventsalsa.dev/encryption/hash"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// HashEmail returns a canonicalized HMAC blind index pointer or nil for empty input.
// Store SQL NULL (never HMAC("")) for empty or erased values.
func HashEmail(hasher *hash.HMACHasher, email string) *string {
	canon := domain.CanonicalizeEmail(email)
	if canon == "" {
		return nil
	}
	digest := hasher.Hash(canon)
	return &digest
}
