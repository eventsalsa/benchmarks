// Package money provides small immutable value helpers for ISO 4217 currency
// validation and last-4 masking of sensitive banking numbers.
package money

import "strings"

// IsValidCurrency reports whether code is a three-letter uppercase ISO 4217 code.
func IsValidCurrency(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

// MaskLast4 returns at most the last four characters of value.
// Empty inputs return an empty string.
func MaskLast4(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= 4 {
		return trimmed
	}
	return trimmed[len(trimmed)-4:]
}
