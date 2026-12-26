package shared

import "strings"

// IsValidCurrency returns true if code is a 3-letter uppercase ASCII ISO 4217 code.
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

// MaskAccountNumber returns a masked representation exposing only the last 4
// characters (e.g., "****6789"). It never returns full account numbers.
func MaskAccountNumber(accountNumber string) string {
	trimmed := strings.TrimSpace(accountNumber)
	if len(trimmed) <= 4 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}
