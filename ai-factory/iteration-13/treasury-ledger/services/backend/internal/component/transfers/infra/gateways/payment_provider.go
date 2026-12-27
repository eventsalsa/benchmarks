// Package gateways implements outbound ACL adapters for external systems
// used by the transfers bounded context.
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

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
)

// PaymentProviderGateway defines the outbound ACL port for submitting transfers
// to the external payment provider.
type PaymentProviderGateway interface {
	SubmitPayment(ctx context.Context, req domain.ProviderDispatchRequest) (providerRef string, err error)
}

// HTTPPaymentProviderGateway calls the configured payment provider HTTP endpoint.
type HTTPPaymentProviderGateway struct {
	baseURL string
	client  *http.Client
}

var _ PaymentProviderGateway = (*HTTPPaymentProviderGateway)(nil)

// NewHTTPPaymentProviderGateway constructs a gateway adapter with an injected HTTP transport.
func NewHTTPPaymentProviderGateway(baseURL string, transport http.RoundTripper, timeout time.Duration) (*HTTPPaymentProviderGateway, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, fmt.Errorf("payment provider base URL is required")
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HTTPPaymentProviderGateway{
		baseURL: trimmed,
		client: &http.Client{
			Transport: transport,
			Timeout:   timeout,
		},
	}, nil
}

type submitPaymentPayload struct {
	TransferID               string  `json:"transfer_id"`
	SourceAccountID          string  `json:"source_account_id"`
	DestinationAccountID     string  `json:"destination_account_id"`
	BeneficiaryName          string  `json:"beneficiary_name"`
	BeneficiaryAccountNumber string  `json:"beneficiary_account_number"`
	BeneficiaryRoutingNumber string  `json:"beneficiary_routing_number"`
	AmountMinor              int64   `json:"amount_minor"`
	Currency                 string  `json:"currency"`
	Reference                *string `json:"reference,omitempty"`
	IdempotencyKey           string  `json:"idempotency_key"`
}

type submitPaymentResponse struct {
	ProviderRef string `json:"provider_ref"`
}

// SubmitPayment sends a payment instruction over HTTP and returns the provider reference.
func (g *HTTPPaymentProviderGateway) SubmitPayment(ctx context.Context, req domain.ProviderDispatchRequest) (string, error) {
	body, err := json.Marshal(submitPaymentPayload{
		TransferID:               req.TransferID,
		SourceAccountID:          req.SourceAccountID,
		DestinationAccountID:     req.DestinationAccountID,
		BeneficiaryName:          req.BeneficiaryName,
		BeneficiaryAccountNumber: req.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: req.BeneficiaryRoutingNumber,
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		Reference:                req.Reference,
		IdempotencyKey:           req.IdempotencyKey,
	})
	if err != nil {
		return "", fmt.Errorf("marshal payment request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/v1/payments", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build payment request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)

	resp, err := g.client.Do(httpReq) //nolint:gosec // baseURL comes from validated runtime config
	if err != nil {
		return "", fmt.Errorf("payment provider request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("payment provider returned status %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read payment provider response: %w", err)
	}
	var parsed submitPaymentResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("decode payment provider response: %w", err)
	}
	if strings.TrimSpace(parsed.ProviderRef) == "" {
		return "", fmt.Errorf("payment provider response missing provider_ref")
	}
	return strings.TrimSpace(parsed.ProviderRef), nil
}
