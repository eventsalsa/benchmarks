package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// NotificationGatewayClient is the Outbound ACL client for sending non-PII customer notifications.
type NotificationGatewayClient struct {
	baseURL string
	client  *http.Client
}

func NewNotificationGatewayClient(baseURL string, client *http.Client) *NotificationGatewayClient {
	return &NotificationGatewayClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  client,
	}
}

type NotificationRequest struct {
	TransferID string `json:"transfer_id"`
	CustomerID string `json:"customer_id"`
	Kind       string `json:"kind"`
	Reason     string `json:"reason,omitempty"`
}

func (c *NotificationGatewayClient) SendNotification(ctx context.Context, req NotificationRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal notification request: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/notifications", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build notification request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("call notification gateway: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notification gateway returned status %d", resp.StatusCode)
	}
	return nil
}
