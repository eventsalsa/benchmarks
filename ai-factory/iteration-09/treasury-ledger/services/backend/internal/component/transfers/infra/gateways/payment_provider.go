package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"eventsalsa.dev/consumer/failure"
)

// PaymentProviderSubmission is the outbound payment-provider submission payload.
type PaymentProviderSubmission struct {
	TransferID               string    `json:"transfer_id"`
	CustomerID               string    `json:"customer_id"`
	AmountMinor              int64     `json:"amount_minor"`
	Currency                 string    `json:"currency"`
	SourceAccountHolder      string    `json:"source_account_holder"`
	SourceAccountNumber      string    `json:"source_account_number"`
	SourceBankCode           string    `json:"source_bank_code"`
	DestinationAccountHolder string    `json:"destination_account_holder"`
	DestinationAccountNumber string    `json:"destination_account_number"`
	DestinationBankCode      string    `json:"destination_bank_code"`
	CreatedAt                time.Time `json:"created_at"`
}

// PaymentProviderGateway submits transfers to the external payment provider.
type PaymentProviderGateway struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewPaymentProviderGateway creates a payment-provider outbound gateway.
func NewPaymentProviderGateway(baseURL, apiKey string, client *http.Client) *PaymentProviderGateway {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &PaymentProviderGateway{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, client: client}
}

// SubmitTransfer sends one transfer submission. Retries rely on the provider honoring Idempotency-Key.
func (g *PaymentProviderGateway) SubmitTransfer(ctx context.Context, req PaymentProviderSubmission) error {
	body, err := json.Marshal(req)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal payment provider request: %w", err))
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/transfers", bytes.NewReader(body))
	if err != nil {
		return failure.Permanent(fmt.Errorf("build payment provider request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.TransferID)
	httpReq.Header.Set("Authorization", "Bearer "+g.apiKey)
	resp, err := g.client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return failure.Retryable(fmt.Errorf("payment provider request failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return classifyHTTPFailure("payment provider", resp.StatusCode)
}

func classifyHTTPFailure(component string, status int) error {
	err := fmt.Errorf("%s returned HTTP %d", component, status)
	switch {
	case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		return failure.Retryable(err)
	default:
		return failure.Permanent(err)
	}
}
