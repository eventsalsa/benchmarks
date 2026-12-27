package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"eventsalsa.dev/consumer/failure"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
)

const defaultClientTimeout = 5 * time.Second

// ErrProviderRejected indicates PaymentProvider permanently rejected a submission (4xx).
var ErrProviderRejected = errors.New("payment provider rejected transfer submission")

// PaymentProviderClient defines the outbound port to the external PaymentProvider.
type PaymentProviderClient interface {
	SubmitTransfer(ctx context.Context, req domain.PaymentSubmissionRequest) error
}

// HTTPPaymentProviderClient implements PaymentProviderClient over HTTP with bounded timeouts.
// It never logs account or routing numbers.
type HTTPPaymentProviderClient struct {
	baseURL string
	client  *http.Client
}

var _ PaymentProviderClient = (*HTTPPaymentProviderClient)(nil)

// NewHTTPPaymentProviderClient constructs a client with configurable timeout and optional http.RoundTripper.
func NewHTTPPaymentProviderClient(baseURL string, timeout time.Duration, transport http.RoundTripper) (*HTTPPaymentProviderClient, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, errors.New("payment provider gateway: baseURL must not be empty")
	}
	if timeout <= 0 {
		timeout = defaultClientTimeout
	}
	return &HTTPPaymentProviderClient{
		baseURL: trimmed,
		client: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}, nil
}

type providerSubmissionPayload struct {
	TransferID               string `json:"transfer_id"`
	SourceAccountID          string `json:"source_account_id"`
	DestinationAccountID     string `json:"destination_account_id"`
	DestinationAccountNumber string `json:"destination_account_number"`
	DestinationRoutingNumber string `json:"destination_routing_number"`
	AmountMinor              int64  `json:"amount_minor"`
	Currency                 string `json:"currency"`
	IdempotencyKey           string `json:"idempotency_key"`
}

// SubmitTransfer posts the payment instruction to PaymentProvider via the outbound ACL.
func (c *HTTPPaymentProviderClient) SubmitTransfer(ctx context.Context, req domain.PaymentSubmissionRequest) error {
	body, err := json.Marshal(providerSubmissionPayload{
		TransferID:               req.TransferID,
		SourceAccountID:          req.SourceAccountID,
		DestinationAccountID:     req.DestinationAccountID,
		DestinationAccountNumber: req.DestinationAccountNumber,
		DestinationRoutingNumber: req.DestinationRoutingNumber,
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		IdempotencyKey:           req.IdempotencyKey,
	})
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal provider submission: %w", err))
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/payments", bytes.NewReader(body))
	if err != nil {
		return failure.Permanent(fmt.Errorf("build provider request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)

	resp, err := c.client.Do(httpReq) //nolint:gosec // URL configured from trusted runtime env.
	if err != nil {
		return fmt.Errorf("payment provider request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
		return failure.Permanent(fmt.Errorf("%w: status %d", ErrProviderRejected, resp.StatusCode))
	}
	return fmt.Errorf("payment provider transient status %d", resp.StatusCode)
}
