package domain

// IsSupportedCurrency reports whether currency is one of the supported ISO-4217 codes.
func IsSupportedCurrency(currency string) bool {
	switch currency {
	case "USD", "EUR", "GBP":
		return true
	default:
		return false
	}
}
