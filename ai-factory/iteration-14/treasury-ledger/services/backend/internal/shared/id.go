package shared

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// IsValidUUID reports whether s is a canonical non-nil hyphenated UUID string.
func IsValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	if s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	allZero := true
	for i := range len(s) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
		if c != '0' {
			allZero = false
		}
	}
	return !allZero
}

// DeterministicUUIDv5 derives a canonical lowercase deterministic RFC 9562 UUID (v8, SHA-256 truncated)
// from namespace and name.
func DeterministicUUIDv5(namespace [16]byte, name string) string {
	h := sha256.New()
	_, _ = h.Write(namespace[:])
	_, _ = h.Write([]byte(name))
	sum := h.Sum(nil)

	var out [16]byte
	copy(out[:], sum[:16])
	out[6] = (out[6] & 0x0f) | 0x80 // RFC 9562 version 8 (custom deterministic SHA-256)
	out[8] = (out[8] & 0x3f) | 0x80 // RFC 4122/9562 variant

	var buf [36]byte
	hex.Encode(buf[0:8], out[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], out[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], out[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], out[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], out[10:16])
	return string(buf[:])
}

// IsValidCurrency reports whether s is a 3-letter uppercase ASCII ISO 4217 code.
func IsValidCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}
	for i := range 3 {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

// journalEntryIdempotencyNamespace derives deterministic entry IDs from idempotency keys.
var journalEntryIdempotencyNamespace = [16]byte{
	0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1,
	0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc9,
}

// DeterministicEntryIDForKey derives a canonical UUID for a journal entry idempotency key.
func DeterministicEntryIDForKey(idempotencyKey string) string {
	return DeterministicUUIDv5(journalEntryIdempotencyNamespace, "treasury-ledger:journal-entry:"+strings.TrimSpace(idempotencyKey))
}

// NormalizeLast4 returns at most the trailing 4 characters of a trimmed account number.
func NormalizeLast4(accountNumber string) string {
	trimmed := strings.TrimSpace(accountNumber)
	if len(trimmed) <= 4 {
		return trimmed
	}
	return trimmed[len(trimmed)-4:]
}
