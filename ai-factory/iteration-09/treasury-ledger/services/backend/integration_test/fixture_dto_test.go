//go:build integration

package integration_test

import "time"

type transferSummaryDTO struct {
	TransferID              string     `json:"transfer_id"`
	CustomerID              string     `json:"customer_id"`
	Status                  string     `json:"status"`
	AmountMinor             int64      `json:"amount_minor"`
	Currency                string     `json:"currency"`
	SourceAccountLast4      string     `json:"source_account_last4"`
	DestinationAccountLast4 string     `json:"destination_account_last4"`
	ProviderReference       *string    `json:"provider_reference"`
	FailureCode             *string    `json:"failure_code"`
	CreatedAt               time.Time  `json:"created_at"`
	UpdatedAt               time.Time  `json:"updated_at"`
	SettledAt               *time.Time `json:"settled_at"`
	FailedAt                *time.Time `json:"failed_at"`
}

type ledgerPostingDTO struct {
	TransferID      string    `json:"transfer_id"`
	DebitAccountID  string    `json:"debit_account_id"`
	CreditAccountID string    `json:"credit_account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	SettledAt       time.Time `json:"settled_at"`
	PostedAt        time.Time `json:"posted_at"`
}

type accountBalanceDTO struct {
	AccountID        string `json:"account_id"`
	Currency         string `json:"currency"`
	DebitTotalMinor  int64  `json:"debit_total_minor"`
	CreditTotalMinor int64  `json:"credit_total_minor"`
	BalanceMinor     int64  `json:"balance_minor"`
}

type complianceReviewDTO struct {
	TransferID     string     `json:"transfer_id"`
	CustomerID     string     `json:"customer_id"`
	AmountMinor    int64      `json:"amount_minor"`
	Currency       string     `json:"currency"`
	ThresholdMinor int64      `json:"threshold_minor"`
	Status         string     `json:"status"`
	Reason         *string    `json:"reason"`
	ReviewerID     *string    `json:"reviewer_id"`
	SettledAt      time.Time  `json:"settled_at"`
	RequestedAt    time.Time  `json:"requested_at"`
	DecidedAt      *time.Time `json:"decided_at"`
}

type errorDTO struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}
