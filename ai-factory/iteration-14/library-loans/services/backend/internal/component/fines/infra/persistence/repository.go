package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/fines/public"
	pubv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// NewAdapter builds the transactional State-Based persistence adapter for Fine.
// LateFeeAssessed, FinePaid, and FineWaived atomically maintain fines.patron_fine_balances
// and newly committed LateFeeAssessed publishes fines.integration.fine_assessed.v1 via fines.outbox
// inside the exact same pgx.Tx.
func NewAdapter(rwDB schemaiso.TxBeginner, pub outbox.Publisher) persistence.Adapter[domain.Fine, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Fine) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadFineForUpdateTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialFine(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			for _, ev := range emitted {
				next = domain.EvolveFine(next, ev)
			}
			inserted, err := saveFineTx(txCtx, tx, id, ver, next)
			if err != nil {
				return err
			}
			if !inserted && ver == 0 {
				// Duplicate loan_id insert suppressed idempotently — do not adjust balance or publish outbox.
				return nil
			}
			if err := upsertFineViewTx(txCtx, tx, next, ver+1); err != nil {
				return err
			}
			return applyBalanceAndOutboxTx(txCtx, tx, pub, state, emitted)
		})
	})
}

func applyBalanceAndOutboxTx(ctx context.Context, tx pgx.Tx, pub outbox.Publisher, prev domain.Fine, emitted []any) error {
	obs, _ := cqrs.ObservabilityFromContext(ctx)
	for _, ev := range emitted {
		switch e := ev.(type) {
		case eventsv1.LateFeeAssessed:
			totalUnpaid, err := incrementBalanceTx(ctx, tx, e.PatronID, e.AmountCents, e.AssessedAt)
			if err != nil {
				return err
			}
			pb := &pubv1.FineAssessed{
				FineId:           e.FineID,
				LoanId:           e.LoanID,
				PatronId:         e.PatronID,
				AmountCents:      e.AmountCents,
				TotalUnpaidCents: totalUnpaid,
				Currency:         e.Currency,
				AssessedAt:       protohelp.ProtoFromTime(e.AssessedAt),
			}
			payload, err := proto.Marshal(pb)
			if err != nil {
				return fmt.Errorf("marshal outbound %s: %w", public.TopicFineAssessed, err)
			}
			eventID := uuid.NewString()
			env := messaging.Envelope{
				Kind:        messaging.KindEvent,
				Scope:       messaging.ScopeContract,
				Type:        public.TopicFineAssessed,
				BC:          "fines",
				ContentType: messaging.ContentTypeProtobuf,
				EventID:     eventID,
				TraceID:     obs.TraceID,
				CausationID: obs.CommandID,
				Encryption:  messaging.EncryptionNone,
			}
			msg, err := outbox.BuildMessage(eventID, env, payload)
			if err != nil {
				return err
			}
			if err := pub.Publish(ctx, tx, public.TopicFineAssessed, msg, "fines", "FineAssessed Outbound ACL"); err != nil {
				return fmt.Errorf("publish outbound %s: %w", public.TopicFineAssessed, err)
			}
		case eventsv1.FinePaid:
			if prev.Status == domain.StatusOpen {
				if err := decrementBalanceTx(ctx, tx, prev.PatronID, prev.AmountCents, e.PaidAt); err != nil {
					return err
				}
			}
		case eventsv1.FineWaived:
			if prev.Status == domain.StatusOpen {
				if err := decrementBalanceTx(ctx, tx, prev.PatronID, prev.AmountCents, e.WaivedAt); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func incrementBalanceTx(ctx context.Context, tx pgx.Tx, patronID string, deltaCents int64, at time.Time) (int64, error) {
	var current int64
	err := tx.QueryRow(ctx, `
		INSERT INTO fines.patron_fine_balances (patron_id, total_unpaid_cents, updated_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (patron_id) DO UPDATE SET
			total_unpaid_cents = fines.patron_fine_balances.total_unpaid_cents + EXCLUDED.total_unpaid_cents,
			updated_at = EXCLUDED.updated_at
		RETURNING total_unpaid_cents
	`, patronID, deltaCents, at.UTC()).Scan(&current)
	return current, err
}

func decrementBalanceTx(ctx context.Context, tx pgx.Tx, patronID string, deltaCents int64, at time.Time) error {
	var current int64
	err := tx.QueryRow(ctx, `
		SELECT total_unpaid_cents
		FROM fines.patron_fine_balances
		WHERE patron_id = $1
		FOR UPDATE
	`, patronID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	next := current - deltaCents
	if next < 0 {
		next = 0
	}
	_, err = tx.Exec(ctx, `
		UPDATE fines.patron_fine_balances
		SET total_unpaid_cents = $2, updated_at = $3
		WHERE patron_id = $1
	`, patronID, next, at.UTC())
	return err
}

func loadFineForUpdateTx(ctx context.Context, tx pgx.Tx, id string) (domain.Fine, int64, error) {
	var (
		f      domain.Fine
		ver    int64
		status string
	)
	err := tx.QueryRow(ctx, `
		SELECT fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents, currency, status, waive_reason, assessed_at, settled_at, version
		FROM fines.fines
		WHERE fine_id = $1
		FOR UPDATE
	`, id).Scan(
		&f.ID, &f.LoanID, &f.PatronID, &f.CopyID, &f.OverdueDays,
		&f.AmountCents, &f.Currency, &status, &f.WaiveReason, &f.AssessedAt, &f.SettledAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Fine{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Fine{}, 0, err
	}
	f.Status = domain.Status(status)
	return f, ver, nil
}

func saveFineTx(ctx context.Context, tx pgx.Tx, id string, expectedVersion int64, f domain.Fine) (bool, error) {
	if expectedVersion == 0 {
		tag, err := tx.Exec(ctx, `
			INSERT INTO fines.fines (
				fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents, currency, status, waive_reason, assessed_at, settled_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 1)
			ON CONFLICT DO NOTHING
		`, id, f.LoanID, f.PatronID, f.CopyID, f.OverdueDays, f.AmountCents, f.Currency, string(f.Status), f.WaiveReason, f.AssessedAt, f.SettledAt)
		if err != nil {
			return false, err
		}
		return tag.RowsAffected() == 1, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE fines.fines
		SET status = $2, waive_reason = $3, settled_at = $4, version = version + 1
		WHERE fine_id = $1 AND version = $5
	`, id, string(f.Status), f.WaiveReason, f.SettledAt, expectedVersion)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, persistence.ErrConcurrencyConflict
	}
	return true, nil
}

func upsertFineViewTx(ctx context.Context, tx pgx.Tx, f domain.Fine, ver int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO fines.patron_fines (
			fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents, currency, status, waive_reason, assessed_at, settled_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (fine_id) DO UPDATE SET
			status = EXCLUDED.status,
			waive_reason = EXCLUDED.waive_reason,
			settled_at = EXCLUDED.settled_at,
			version = EXCLUDED.version
	`, f.ID, f.LoanID, f.PatronID, f.CopyID, f.OverdueDays, f.AmountCents, f.Currency, string(f.Status), f.WaiveReason, f.AssessedAt, f.SettledAt, ver)
	return err
}

// FineRow represents a read-model row from fines.patron_fines.
type FineRow struct {
	FineID      string
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	AmountCents int64
	Currency    string
	Status      string
	WaiveReason *string
	AssessedAt  time.Time
	SettledAt   *time.Time
	Version     int64
}
