package persistence

import (
	"fmt"

	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

// DecodeEvent decodes a persisted Expense event, upcasting historical ExpenseApproved v1 payloads to v2.
func DecodeEvent(pe store.PersistedEvent) (domain.Event, error) {
	if pe.EventType == "ExpenseApproved" && pe.EventVersion == 1 {
		legacy, err := FromExpenseApprovedV1(pe)
		if err != nil {
			return nil, fmt.Errorf("decode ExpenseApproved v1: %w", err)
		}
		return eventsv2.UpcastFrom(legacy), nil
	}
	decoded, err := FromESEventAs[domain.Event](pe)
	if err != nil {
		return nil, fmt.Errorf("decode %s v%d: %w", pe.EventType, pe.EventVersion, err)
	}
	return decoded, nil
}
