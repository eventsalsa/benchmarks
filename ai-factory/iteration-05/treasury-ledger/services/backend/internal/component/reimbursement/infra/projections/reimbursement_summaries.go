package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
	reimbursementv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	reimbursementv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
)

type ReimbursementSummaries struct{}

func NewReimbursementSummaries() *ReimbursementSummaries {
	return &ReimbursementSummaries{}
}

func (p *ReimbursementSummaries) Name() string {
	return "reimbursement_summaries"
}

func (p *ReimbursementSummaries) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "PayoutRequested":
		return p.applyRequested(ctx, tx, event)
	case "PayoutSucceeded":
		return p.applySucceeded(ctx, tx, event)
	case "PayoutFailed":
		return p.applyFailed(ctx, tx, event)
	default:
		return nil
	}
}

func (p *ReimbursementSummaries) applyRequested(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev reimbursementv2.PayoutRequested
	switch event.EventVersion {
	case 1:
		var legacy reimbursementv1.PayoutRequested
		if err := json.Unmarshal(event.Payload, &legacy); err != nil {
			return err
		}
		ev = reimbursementv2.Upcast(legacy)
	case 2:
		if err := json.Unmarshal(event.Payload, &ev); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported PayoutRequested event version %d", event.EventVersion)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO reimbursement.reimbursement_summaries (
			reimbursement_id, expense_id, employee_id, currency, amount_cents,
			cost_center, status, requested_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (reimbursement_id) DO UPDATE SET
			expense_id = EXCLUDED.expense_id,
			employee_id = EXCLUDED.employee_id,
			currency = EXCLUDED.currency,
			amount_cents = EXCLUDED.amount_cents,
			cost_center = EXCLUDED.cost_center,
			status = EXCLUDED.status,
			requested_at = EXCLUDED.requested_at,
			version = EXCLUDED.version
		WHERE reimbursement.reimbursement_summaries.version < EXCLUDED.version
	`, ev.ReimbursementID, ev.ExpenseID, ev.EmployeeID, ev.Currency, ev.AmountCents, ev.CostCenter, string(domain.StatusRequested), ev.RequestedAt, event.StreamVersion)
	return err
}

func (p *ReimbursementSummaries) applySucceeded(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev reimbursementv1.PayoutSucceeded
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE reimbursement.reimbursement_summaries
		SET status = $2, bank_reference = $3, settled_at = $4, version = $5
		WHERE reimbursement_id = $1 AND version < $5
	`, ev.ReimbursementID, string(domain.StatusSucceeded), ev.BankReference, ev.SettledAt, event.StreamVersion)
	return err
}

func (p *ReimbursementSummaries) applyFailed(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var ev reimbursementv1.PayoutFailed
	if err := json.Unmarshal(event.Payload, &ev); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		UPDATE reimbursement.reimbursement_summaries
		SET status = $2, failure_reason = $3, failed_at = $4, version = $5
		WHERE reimbursement_id = $1 AND version < $5
	`, ev.ReimbursementID, string(domain.StatusFailed), ev.FailureReason, ev.FailedAt, event.StreamVersion)
	return err
}

var _ cqrspostgres.Projection = (*ReimbursementSummaries)(nil)
