package shared

// MaxAmountCents is the inclusive upper bound for expense and reimbursement amounts.
const MaxAmountCents int64 = 10_000_000

// IsSupportedCurrency reports whether code is an accepted uppercase ISO-4217 currency.
func IsSupportedCurrency(code string) bool {
	switch code {
	case "USD", "EUR", "GBP":
		return true
	default:
		return false
	}
}
