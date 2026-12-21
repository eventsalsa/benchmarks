package cqrs

import (
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
)

// Handlers adapts payouts domain decisions onto command handlers.
type Handlers struct {
	adapter persistence.Adapter[domain.Payout, any]
	clock   func() time.Time
}

// NewHandlers returns command handlers backed by the payouts persistence adapter.
func NewHandlers(adapter persistence.Adapter[domain.Payout, any]) *Handlers {
	return &Handlers{adapter: adapter, clock: time.Now}
}

// Register binds payouts public and internal commands onto bus.
func (h *Handlers) Register(bus *command.Bus) error {
	if err := h.registerQueuePayout(bus); err != nil {
		return err
	}
	if err := h.registerRecordPayoutExecuted(bus); err != nil {
		return err
	}
	if err := h.registerRecordPayoutFailed(bus); err != nil {
		return err
	}
	return h.registerRetryPayout(bus)
}

func (h *Handlers) timestamp() string {
	return h.clock().UTC().Format(time.RFC3339)
}

func streamID(id string) string {
	if strings.TrimSpace(id) == "" {
		return "_invalid_"
	}
	return id
}
