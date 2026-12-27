// Package gateways implements outbound ACL adapters for external systems
// used by the ledger bounded context.
package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
)

// NotificationService defines the outbound ACL port for customer settlement notifications.
type NotificationService interface {
	SendSettlementNotification(ctx context.Context, req domain.CustomerNotificationRequest) error
}

// HTTPNotificationService sends settlement notifications over HTTP.
type HTTPNotificationService struct {
	baseURL string
	client  *http.Client
}

var _ NotificationService = (*HTTPNotificationService)(nil)

// NewHTTPNotificationService constructs a notification adapter with an injected HTTP transport.
func NewHTTPNotificationService(baseURL string, transport http.RoundTripper, timeout time.Duration) (*HTTPNotificationService, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return nil, fmt.Errorf("notification service base URL is required")
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HTTPNotificationService{
		baseURL: trimmed,
		client: &http.Client{
			Transport: transport,
			Timeout:   timeout,
		},
	}, nil
}

type notificationPayload struct {
	JournalEntryID  string    `json:"journal_entry_id"`
	TransferID      string    `json:"transfer_id"`
	DebitAccountID  string    `json:"debit_account_id"`
	CreditAccountID string    `json:"credit_account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	ProviderRef     string    `json:"provider_ref"`
	EntryType       string    `json:"entry_type,omitempty"`
	ReversedBy      string    `json:"reversed_by,omitempty"`
	Reason          string    `json:"reason,omitempty"`
	PostedAt        time.Time `json:"posted_at"`
}

// SendSettlementNotification posts a non-sensitive settlement notification.
func (s *HTTPNotificationService) SendSettlementNotification(ctx context.Context, req domain.CustomerNotificationRequest) error {
	body, err := json.Marshal(notificationPayload{
		JournalEntryID:  req.JournalEntryID,
		TransferID:      req.TransferID,
		DebitAccountID:  req.DebitAccountID,
		CreditAccountID: req.CreditAccountID,
		AmountMinor:     req.AmountMinor,
		Currency:        req.Currency,
		ProviderRef:     req.ProviderRef,
		EntryType:       req.EntryType,
		ReversedBy:      req.ReversedBy,
		Reason:          req.Reason,
		PostedAt:        req.PostedAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("marshal notification payload: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/v1/notifications", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build notification request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(httpReq) //nolint:gosec // baseURL comes from validated runtime config
	if err != nil {
		return fmt.Errorf("notification service request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("notification service returned status %d", resp.StatusCode)
	}
	return nil
}
