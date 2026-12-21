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

	"eventsalsa.dev/consumer/failure"
)

// ErrPermanentRefusal identifies a permanent bank refusal response.
var ErrPermanentRefusal = errors.New("bank payout permanently refused")

// PermanentRefusalError carries the HTTP status and reason of a permanent bank refusal.
type PermanentRefusalError struct {
	StatusCode int
	Reason     string
}

// Error implements error.
func (e *PermanentRefusalError) Error() string {
	return fmt.Sprintf("%s: status %d: %s", ErrPermanentRefusal.Error(), e.StatusCode, e.Reason)
}

// Unwrap exposes ErrPermanentRefusal to errors.Is callers.
func (e *PermanentRefusalError) Unwrap() error {
	return ErrPermanentRefusal
}

// TransferRequest is the outbound BankPayoutGateway transfer payload.
type TransferRequest struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// BankPayoutGateway is the HTTP ACL adapter for the external BankPayoutGateway.
type BankPayoutGateway struct {
	client  *http.Client
	baseURL string
}

// NewBankPayoutGateway constructs the gateway targeting baseURL with an injected client.
func NewBankPayoutGateway(baseURL string, client *http.Client) *BankPayoutGateway {
	return &BankPayoutGateway{
		client:  client,
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

// RequestTransfer posts a transfer request with Idempotency-Key set to payout_id.
func (g *BankPayoutGateway) RequestTransfer(ctx context.Context, req TransferRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal transfer request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/v1/transfers", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build transfer request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.PayoutID)

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return failure.Retryable(fmt.Errorf("bank gateway transport error: %w", err))
	}
	defer resp.Body.Close()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if readErr != nil {
		return failure.Retryable(fmt.Errorf("read bank gateway response: %w", readErr))
	}

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted {
		return nil
	}
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity {
		return &PermanentRefusalError{
			StatusCode: resp.StatusCode,
			Reason:     refusalReason(resp.StatusCode, responseBody),
		}
	}
	return failure.Retryable(fmt.Errorf("bank gateway status %d: %s", resp.StatusCode, strings.TrimSpace(string(responseBody))))
}

func refusalReason(statusCode int, body []byte) string {
	var decoded struct {
		Reason string `json:"reason"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(body, &decoded); err == nil {
		if strings.TrimSpace(decoded.Reason) != "" {
			return strings.TrimSpace(decoded.Reason)
		}
		if strings.TrimSpace(decoded.Error) != "" {
			return strings.TrimSpace(decoded.Error)
		}
	}
	if trimmed := strings.TrimSpace(string(body)); trimmed != "" {
		return trimmed
	}
	return fmt.Sprintf("bank refused payout with status %d", statusCode)
}
