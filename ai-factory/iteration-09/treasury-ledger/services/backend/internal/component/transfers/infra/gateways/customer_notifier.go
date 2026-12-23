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

// SettlementNotification is the outbound customer-notification payload.
type SettlementNotification struct {
	NotificationID string    `json:"notification_id"`
	TransferID     string    `json:"transfer_id"`
	CustomerID     string    `json:"customer_id"`
	Template       string    `json:"template"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	SettledAt      time.Time `json:"settled_at"`
}

// CustomerNotifierGateway delivers customer notifications over HTTP.
type CustomerNotifierGateway struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// NewCustomerNotifierGateway creates a customer-notifier outbound gateway.
func NewCustomerNotifierGateway(baseURL, apiKey string, client *http.Client) *CustomerNotifierGateway {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &CustomerNotifierGateway{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, client: client}
}

// NotifySettlement delivers one transfer-settled notification.
func (g *CustomerNotifierGateway) NotifySettlement(ctx context.Context, req SettlementNotification) error {
	body, err := json.Marshal(req)
	if err != nil {
		return failure.Permanent(fmt.Errorf("marshal customer notification: %w", err))
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/notifications", bytes.NewReader(body))
	if err != nil {
		return failure.Permanent(fmt.Errorf("build customer notification request: %w", err))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Idempotency-Key", req.TransferID)
	httpReq.Header.Set("Authorization", "Bearer "+g.apiKey)
	resp, err := g.client.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return failure.Retryable(fmt.Errorf("customer notifier request failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return classifyHTTPFailure("customer notifier", resp.StatusCode)
}
