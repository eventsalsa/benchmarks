package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

const rawSecretBytes = 32

// KioskSecretHasher computes and verifies keyed HMAC-SHA256 hashes for opaque kiosk secrets.
type KioskSecretHasher struct {
	pepper []byte
}

// NewKioskSecretHasher validates pepper and returns a KioskSecretHasher.
func NewKioskSecretHasher(pepper []byte) (*KioskSecretHasher, error) {
	if len(pepper) < 16 {
		return nil, errors.New("kiosk pepper must be at least 16 bytes")
	}
	cloned := make([]byte, len(pepper))
	copy(cloned, pepper)
	return &KioskSecretHasher{pepper: cloned}, nil
}

// GenerateSecret returns a cryptographically random URL-safe opaque kiosk secret.
func (h *KioskSecretHasher) GenerateSecret() (string, error) {
	buf := make([]byte, rawSecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate kiosk secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// Hash computes the hex-encoded HMAC-SHA256 verifier hash of secret.
func (h *KioskSecretHasher) Hash(secret string) string {
	mac := hmac.New(sha256.New, h.pepper)
	_, _ = mac.Write([]byte(secret))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify compares secret against storedHexHash in constant time.
func (h *KioskSecretHasher) Verify(secret, storedHexHash string) bool {
	if secret == "" || storedHexHash == "" {
		return false
	}
	expected := h.Hash(secret)
	return hmac.Equal([]byte(expected), []byte(storedHexHash))
}
