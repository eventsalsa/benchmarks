package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"treasury-ledger/backend/internal/component/payouts/domain"
)

const maxBankResponseBytes = 1 << 20

type transferRequest struct {
	PayoutID    string `json:"payout_id"`
	AmountCents int64  `json:"amount_cents"`
}

type transferResponse struct {
	ExternalRef string `json:"external_ref"`
	Reference   string `json:"reference"`
}

type bankErrorResponse struct {
	FailureCode string `json:"failure_code"`
	Reason      string `json:"reason"`
	Error       string `json:"error"`
}

// BankPayoutGateway is the outbound anti-corruption HTTP client for the bank payout API.
type BankPayoutGateway struct {
	client  *http.Client
	baseURL string
}

// NewBankPayoutGateway constructs a bank gateway targeting baseURL.
func NewBankPayoutGateway(baseURL string, client *http.Client) *BankPayoutGateway {
	return &BankPayoutGateway{
		client:  client,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

// SubmitTransfer posts a payout transfer to POST /transfers with Idempotency-Key set to payoutID.
func (g *BankPayoutGateway) SubmitTransfer(ctx context.Context, payoutID string, amountCents int64) (domain.BankTransferOutcome, error) {
	payload, err := json.Marshal(transferRequest{PayoutID: payoutID, AmountCents: amountCents})
	if err != nil {
		return domain.BankTransferOutcome{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/transfers", bytes.NewReader(payload))
	if err != nil {
		return domain.BankTransferOutcome{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", payoutID)

	resp, err := g.client.Do(req) //nolint:gosec // G704: URL is built from trusted configured bank base URL.
	if err != nil {
		return domain.BankTransferOutcome{}, fmt.Errorf("bank payout request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBankResponseBytes))
	if err != nil {
		return domain.BankTransferOutcome{}, fmt.Errorf("read bank payout response: %w", err)
	}

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return acceptedOutcome(payoutID, body), nil
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity:
		return rejectedOutcome(resp.StatusCode, body), nil
	default:
		return domain.BankTransferOutcome{}, fmt.Errorf(
			"bank payout gateway returned status %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}
}

func acceptedOutcome(payoutID string, body []byte) domain.BankTransferOutcome {
	externalRef := payoutID
	if len(bytes.TrimSpace(body)) == 0 {
		return domain.BankTransferOutcome{Status: domain.BankTransferAccepted, ExternalRef: externalRef}
	}
	var parsed transferResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.BankTransferOutcome{Status: domain.BankTransferAccepted, ExternalRef: externalRef}
	}
	if parsed.ExternalRef != "" {
		externalRef = parsed.ExternalRef
	} else if parsed.Reference != "" {
		externalRef = parsed.Reference
	}
	return domain.BankTransferOutcome{Status: domain.BankTransferAccepted, ExternalRef: externalRef}
}

func rejectedOutcome(statusCode int, body []byte) domain.BankTransferOutcome {
	failureCode := fmt.Sprintf("bank_http_%d", statusCode)
	reason := http.StatusText(statusCode)
	var parsed bankErrorResponse
	if err := json.Unmarshal(body, &parsed); err == nil {
		if parsed.FailureCode != "" {
			failureCode = parsed.FailureCode
		}
		if parsed.Reason != "" {
			reason = parsed.Reason
		} else if parsed.Error != "" {
			reason = parsed.Error
		}
	} else if trimmed := strings.TrimSpace(string(body)); trimmed != "" {
		reason = trimmed
	}
	return domain.BankTransferOutcome{
		Status:      domain.BankTransferRejected,
		FailureCode: failureCode,
		Reason:      reason,
	}
}
