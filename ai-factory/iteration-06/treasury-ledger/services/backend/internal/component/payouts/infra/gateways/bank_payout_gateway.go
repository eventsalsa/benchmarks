// Package gateways contains the outbound HTTP client for the BankPayoutGateway external system.
package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const requestTimeout = 2 * time.Second

// Request is the payload sent to BankPayoutGateway.
type Request struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	EmployeeID  string `json:"employee_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
}

// Response captures the BankPayoutGateway HTTP result.
type Response struct {
	StatusCode    int
	Reference     string
	DeclineReason string
}

// BankPayoutGateway is the outbound ACL port used by BankPayoutPolicy.
type BankPayoutGateway interface {
	Execute(ctx context.Context, req Request) (Response, error)
}

// HTTPBankPayoutGateway calls BankPayoutGateway over HTTP.
type HTTPBankPayoutGateway struct {
	client  *http.Client
	baseURL string
}

// NewHTTPBankPayoutGateway builds a real HTTP gateway client with an injected *http.Client.
func NewHTTPBankPayoutGateway(client *http.Client, baseURL string) *HTTPBankPayoutGateway {
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	return &HTTPBankPayoutGateway{client: client, baseURL: strings.TrimRight(baseURL, "/")}
}

type gatewayResponseBody struct {
	GatewayRef    string `json:"gateway_ref"`
	Reason        string `json:"reason"`
	DeclineReason string `json:"decline_reason"`
}

// Execute posts a payout request with Idempotency-Key set to payout_id.
func (g *HTTPBankPayoutGateway) Execute(ctx context.Context, req Request) (Response, error) {
	callCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	payload, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, g.baseURL+"/payouts", bytes.NewReader(payload))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.PayoutID)

	resp, err := g.client.Do(httpReq)
	if err != nil {
		return Response{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var parsed gatewayResponseBody
	_ = json.Unmarshal(body, &parsed)
	reason := parsed.DeclineReason
	if reason == "" {
		reason = parsed.Reason
	}
	reference := parsed.GatewayRef
	if reference == "" {
		reference = resp.Header.Get("X-Gateway-Reference")
	}
	return Response{
		StatusCode:    resp.StatusCode,
		Reference:     reference,
		DeclineReason: reason,
	}, nil
}
