package v1

// GetAccountBalances reads balances for an account, optionally filtered by currency.
type GetAccountBalances struct {
	AccountID string
	Currency  string
}

// AccountBalance is one account-currency balance read model.
type AccountBalance struct {
	AccountID        string
	Currency         string
	DebitTotalMinor  int64
	CreditTotalMinor int64
	BalanceMinor     int64
}
