package domain

import (
	"strings"
	"unicode/utf8"
)

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for i := 0; i < len(currency); i++ {
		if currency[i] < 'A' || currency[i] > 'Z' {
			return false
		}
	}
	return true
}

func validBankingDetails(values ...string) bool {
	for i, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return false
		}
		maxLength := maxBankCodeLength
		switch i {
		case 0, 3:
			maxLength = maxAccountHolderLength
		case 1, 4:
			maxLength = maxAccountNumberLength
		}
		if utf8.RuneCountInString(trimmed) > maxLength {
			return false
		}
	}
	return true
}
