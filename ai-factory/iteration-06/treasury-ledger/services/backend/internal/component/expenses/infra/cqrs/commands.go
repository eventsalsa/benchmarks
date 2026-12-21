package cqrs

import (
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
)

// Handlers adapts expenses domain decisions onto command handlers.
type Handlers struct {
	adapter persistence.Adapter[domain.Expense, any]
	clock   func() time.Time
}

// NewHandlers returns command handlers backed by the expenses persistence adapter.
func NewHandlers(adapter persistence.Adapter[domain.Expense, any]) *Handlers {
	return &Handlers{adapter: adapter, clock: time.Now}
}

// Register binds every public expenses command onto bus.
func (h *Handlers) Register(bus *command.Bus) error {
	if err := h.registerSubmitExpense(bus); err != nil {
		return err
	}
	if err := h.registerAttachReceipt(bus); err != nil {
		return err
	}
	if err := h.registerApproveExpense(bus); err != nil {
		return err
	}
	return h.registerRejectExpense(bus)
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
