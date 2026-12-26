package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// PaymentProviderClient is the Outbound ACL client for submitting payouts to PaymentProvider.
type PaymentProviderClient struct {
	baseURL string
	client  *http.Client
}

func NewPaymentProviderClient(baseURL string, client *http.Client) *PaymentProviderClient {
	return &PaymentProviderClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

type SubmitPayoutRequest struct {
	TransferID           string `json:"transfer_id"`
	IdempotencyKey       string `json:"idempotency_key"`
	AmountMinor          int64  `json:"amount_minor"`
	Currency             string `json:"currency"`
	SourceAccountID      string `json:"source_account_id"`
	DestinationAccountID string `json:"destination_account_id"`
}

type SubmitPayoutResponse struct {
	ProviderReference string `json:"provider_reference"`
}

func (c *PaymentProviderClient) SubmitPayout(ctx context.Context, req SubmitPayoutRequest) (string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("marshal payout request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/payouts", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build payout request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if req.IdempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("call payment provider: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("payment provider returned status %d", resp.StatusCode)
	}

	var out SubmitPayoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("decode payout response: %w", err)
	}
	if strings.TrimSpace(out.ProviderReference) == "" {
		return "", fmt.Errorf("payment provider returned empty reference")
	}
	return out.ProviderReference, nil
}
