package shared

// SupportedCurrencies enumerates the uppercase ISO-4217 currencies accepted across bounded contexts.
func IsSupportedCurrency(code string) bool {
	switch code {
	case "USD", "EUR", "GBP":
		return true
	default:
		return false
	}
}
