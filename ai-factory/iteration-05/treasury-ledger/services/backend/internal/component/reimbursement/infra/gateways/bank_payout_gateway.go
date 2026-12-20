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
	"unicode/utf8"

	"eventsalsa.dev/consumer/failure"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
)

const (
	requestTimeout      = 5 * time.Second
	maxBodyBytes        = 1 << 20
	maxBankReferenceLen = 120
	maxFailureReasonLen = 200
)

type TransferRequest = domain.BankPayoutRequest
type TransferResult = domain.BankPayoutResult

type BankPayoutGateway struct {
	client  *http.Client
	baseURL string
}

func NewBankPayoutGateway(client *http.Client, baseURL string) *BankPayoutGateway {
	return &BankPayoutGateway{
		client:  client,
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

type transferRequestPayload struct {
	ReimbursementID string `json:"reimbursement_id"`
	ExpenseID       string `json:"expense_id"`
	EmployeeID      string `json:"employee_id"`
	Currency        string `json:"currency"`
	AmountCents     int64  `json:"amount_cents"`
}

type transferSuccessPayload struct {
	BankReference string `json:"bank_reference"`
}

type transferDeclinePayload struct {
	Reason string `json:"reason"`
}

func (g *BankPayoutGateway) Transfer(ctx context.Context, req domain.BankPayoutRequest) (domain.BankPayoutResult, error) {
	payload, err := json.Marshal(transferRequestPayload{
		ReimbursementID: req.ReimbursementID,
		ExpenseID:       req.ExpenseID,
		EmployeeID:      req.EmployeeID,
		Currency:        req.Currency,
		AmountCents:     req.AmountCents,
	})
	if err != nil {
		return domain.BankPayoutResult{}, failure.Permanent(fmt.Errorf("encode bank payout request: %w", err))
	}
	requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(requestCtx, http.MethodPost, g.baseURL+"/payouts", bytes.NewReader(payload))
	if err != nil {
		return domain.BankPayoutResult{}, failure.Permanent(fmt.Errorf("build bank payout request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.ReimbursementID)

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return domain.BankPayoutResult{}, failure.Retryable(fmt.Errorf("bank payout request failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices:
		return decodeSuccess(resp)
	case resp.StatusCode >= http.StatusBadRequest && resp.StatusCode < http.StatusInternalServerError:
		return decodeDecline(resp)
	default:
		return domain.BankPayoutResult{}, failure.Retryable(fmt.Errorf("bank payout unexpected status %d", resp.StatusCode))
	}
}

func decodeSuccess(resp *http.Response) (domain.BankPayoutResult, error) {
	var body transferSuccessPayload
	decoder := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes))
	if err := decoder.Decode(&body); err != nil {
		return domain.BankPayoutResult{}, failure.Permanent(fmt.Errorf("decode bank payout response: %w", err))
	}
	reference := strings.TrimSpace(body.BankReference)
	if reference == "" {
		return domain.BankPayoutResult{}, failure.Permanent(errors.New("bank payout response missing bank_reference"))
	}
	if len(reference) > maxBankReferenceLen {
		return domain.BankPayoutResult{}, failure.Permanent(fmt.Errorf("bank payout bank_reference exceeds %d bytes", maxBankReferenceLen))
	}
	return domain.BankPayoutResult{BankReference: reference}, nil
}

func decodeDecline(resp *http.Response) (domain.BankPayoutResult, error) {
	var body transferDeclinePayload
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&body)
	reason := strings.TrimSpace(body.Reason)
	if reason == "" {
		reason = strings.TrimSpace(http.StatusText(resp.StatusCode))
	}
	if reason == "" {
		reason = fmt.Sprintf("bank declined payout with status %d", resp.StatusCode)
	}
	return domain.BankPayoutResult{Declined: true, FailureReason: truncateUTF8(reason, maxFailureReasonLen)}, nil
}

func truncateUTF8(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	return value[:cut]
}
