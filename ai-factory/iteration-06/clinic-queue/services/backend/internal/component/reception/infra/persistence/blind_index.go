package persistence

import (
	"strings"
	"unicode"

	"eventsalsa.dev/encryption/hash"
)

// BlindIndexer computes deterministic exact-match HMAC digests for contact fields.
type BlindIndexer struct {
	hasher *hash.HMACHasher
}

// NewBlindIndexer constructs an HMAC blind indexer with a dedicated secret.
func NewBlindIndexer(secret []byte) *BlindIndexer {
	if len(secret) == 0 {
		panic("reception persistence: blind index secret must not be empty")
	}
	return &BlindIndexer{hasher: hash.NewHMACHasher(secret)}
}

// CanonicalEmail normalizes email inputs with TrimSpace and ToLower.
func CanonicalEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// CanonicalPhone preserves digits and an optional leading '+' while stripping
// whitespace, hyphens, and parentheses.
func CanonicalPhone(phone string) string {
	var out strings.Builder
	for _, r := range strings.TrimSpace(phone) {
		switch {
		case unicode.IsDigit(r):
			out.WriteRune(r)
		case r == '+' && out.Len() == 0:
			out.WriteRune(r)
		}
	}
	return out.String()
}

// EmailIndex returns the blind index bytes for a canonicalized email, or nil for empty input.
func (b *BlindIndexer) EmailIndex(email string) []byte {
	return b.index(CanonicalEmail(email))
}

// PhoneIndex returns the blind index bytes for a canonicalized phone, or nil for empty input.
func (b *BlindIndexer) PhoneIndex(phone string) []byte {
	return b.index(CanonicalPhone(phone))
}

func (b *BlindIndexer) index(canonical string) []byte {
	if canonical == "" {
		return nil
	}
	return []byte(b.hasher.Hash(canonical))
}
