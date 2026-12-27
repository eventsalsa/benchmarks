package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/loans/public"
	pubv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

const (
	pgUniqueViolation   = "23505"
	activeCopyLoanIndex = "idx_loans_active_copy"
)

// CheckoutScopeKey passes non-transactional lookup IDs so NewCheckoutAdapter loads
// eligibility, availability, and active loan count inside the write transaction.
type CheckoutScope struct {
	PatronID string
	CopyID   string
}

// LoanTxState wraps domain.Loan with same-tx replicated facts for checkout validation.
type LoanTxState struct {
	Loan            domain.Loan
	PatronStatus    string
	CopyStatus      string
	ActiveLoanCount int
}

// NewCheckoutAdapter builds the State-Based persistence adapter for CheckoutCopy.
// It locks the patron_eligibility row inside the write tx to serialize the 5-loan limit
// and relies on idx_loans_active_copy partial unique index against concurrent double-checkout.
func NewCheckoutAdapter(rwDB schemaiso.TxBeginner, pub outbox.Publisher) persistence.Adapter[LoanTxState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(LoanTxState) ([]any, error)) error {
		scope, _ := checkoutScopeFromCtx(ctx)
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			loan, ver, err := loadLoanForUpdateTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				loan, ver = domain.InitialLoan(id), 0
			} else if err != nil {
				return err
			}
			var state LoanTxState
			state.Loan = loan
			if scope.PatronID != "" {
				pStatus, pErr := loadPatronStatusForUpdateTx(txCtx, tx, scope.PatronID)
				if pErr != nil {
					return pErr
				}
				state.PatronStatus = pStatus
				cnt, cErr := countActiveLoansTx(txCtx, tx, scope.PatronID)
				if cErr != nil {
					return cErr
				}
				state.ActiveLoanCount = cnt
			}
			if scope.CopyID != "" {
				cStatus, cErr := loadCopyStatusForUpdateTx(txCtx, tx, scope.CopyID)
				if cErr != nil {
					return cErr
				}
				state.CopyStatus = cStatus
			}

			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := loan
			for _, ev := range emitted {
				next = domain.EvolveLoan(next, ev)
			}
			if err := saveLoanTx(txCtx, tx, id, ver, next); err != nil {
				return err
			}
			if err := upsertLoanViewTx(txCtx, tx, next, ver+1); err != nil {
				return err
			}
			return publishOutboundTx(txCtx, tx, pub, emitted)
		})
	})
}

// NewLoanAdapter builds the State-Based persistence adapter for ReturnCopy.
func NewLoanAdapter(rwDB schemaiso.TxBeginner, pub outbox.Publisher) persistence.Adapter[domain.Loan, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Loan) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			loan, ver, err := loadLoanForUpdateTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				loan, ver = domain.InitialLoan(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(loan)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := loan
			for _, ev := range emitted {
				next = domain.EvolveLoan(next, ev)
			}
			if err := saveLoanTx(txCtx, tx, id, ver, next); err != nil {
				return err
			}
			if err := upsertLoanViewTx(txCtx, tx, next, ver+1); err != nil {
				return err
			}
			return publishOutboundTx(txCtx, tx, pub, emitted)
		})
	})
}

// NewPatronEligibilityAdapter builds the State-Based adapter for PatronEligibility.
func NewPatronEligibilityAdapter(rwDB schemaiso.TxBeginner) persistence.Adapter[domain.PatronEligibility, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.PatronEligibility) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var cur domain.PatronEligibility
			var ver int64
			err := tx.QueryRow(txCtx, `
				SELECT patron_id, status, updated_at, version
				FROM loans.patron_eligibility
				WHERE patron_id = $1
				FOR UPDATE
			`, id).Scan(&cur.PatronID, &cur.Status, &cur.UpdatedAt, &ver)
			if errors.Is(err, pgx.ErrNoRows) {
				cur, ver = domain.InitialPatronEligibility(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(cur)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := cur
			for _, ev := range emitted {
				next = domain.EvolvePatronEligibility(next, ev)
			}
			if ver == 0 {
				tag, execErr := tx.Exec(txCtx, `
					INSERT INTO loans.patron_eligibility (patron_id, status, updated_at, version)
					VALUES ($1, $2, $3, 1)
					ON CONFLICT (patron_id) DO NOTHING
				`, next.PatronID, next.Status, next.UpdatedAt)
				if execErr != nil {
					return execErr
				}
				if tag.RowsAffected() == 0 {
					return persistence.ErrConcurrencyConflict
				}
				return nil
			}
			tag, execErr := tx.Exec(txCtx, `
				UPDATE loans.patron_eligibility
				SET status = $2, updated_at = $3, version = version + 1
				WHERE patron_id = $1 AND version = $4
			`, next.PatronID, next.Status, next.UpdatedAt, ver)
			if execErr != nil {
				return execErr
			}
			if tag.RowsAffected() == 0 {
				return persistence.ErrConcurrencyConflict
			}
			return nil
		})
	})
}

// NewCopyAvailabilityAdapter builds the State-Based adapter for CopyAvailability.
func NewCopyAvailabilityAdapter(rwDB schemaiso.TxBeginner) persistence.Adapter[domain.CopyAvailability, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.CopyAvailability) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var cur domain.CopyAvailability
			var ver int64
			err := tx.QueryRow(txCtx, `
				SELECT copy_id, status, updated_at, version
				FROM loans.copy_availability
				WHERE copy_id = $1
				FOR UPDATE
			`, id).Scan(&cur.CopyID, &cur.Status, &cur.UpdatedAt, &ver)
			if errors.Is(err, pgx.ErrNoRows) {
				cur, ver = domain.InitialCopyAvailability(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(cur)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := cur
			for _, ev := range emitted {
				next = domain.EvolveCopyAvailability(next, ev)
			}
			if ver == 0 {
				tag, execErr := tx.Exec(txCtx, `
					INSERT INTO loans.copy_availability (copy_id, status, updated_at, version)
					VALUES ($1, $2, $3, 1)
					ON CONFLICT (copy_id) DO NOTHING
				`, next.CopyID, next.Status, next.UpdatedAt)
				if execErr != nil {
					return execErr
				}
				if tag.RowsAffected() == 0 {
					return persistence.ErrConcurrencyConflict
				}
				return nil
			}
			tag, execErr := tx.Exec(txCtx, `
				UPDATE loans.copy_availability
				SET status = $2, updated_at = $3, version = version + 1
				WHERE copy_id = $1 AND version = $4
			`, next.CopyID, next.Status, next.UpdatedAt, ver)
			if execErr != nil {
				return execErr
			}
			if tag.RowsAffected() == 0 {
				return persistence.ErrConcurrencyConflict
			}
			return nil
		})
	})
}

type checkoutScopeCtxKey struct{}

// WithCheckoutScope attaches patron/copy lookup identifiers (never transactions) to ctx.
func WithCheckoutScope(ctx context.Context, scope CheckoutScope) context.Context {
	return context.WithValue(ctx, checkoutScopeCtxKey{}, scope)
}

func checkoutScopeFromCtx(ctx context.Context) (CheckoutScope, bool) {
	s, ok := ctx.Value(checkoutScopeCtxKey{}).(CheckoutScope)
	return s, ok
}

func loadLoanForUpdateTx(ctx context.Context, tx pgx.Tx, id string) (domain.Loan, int64, error) {
	var (
		l      domain.Loan
		ver    int64
		status string
	)
	err := tx.QueryRow(ctx, `
		SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, overdue_days, damaged, version
		FROM loans.loans
		WHERE loan_id = $1
		FOR UPDATE
	`, id).Scan(&l.ID, &l.PatronID, &l.CopyID, &status, &l.CheckedOutAt, &l.DueAt, &l.ReturnedAt, &l.OverdueDays, &l.Damaged, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Loan{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Loan{}, 0, err
	}
	l.Status = domain.LoanStatus(status)
	return l, ver, nil
}

func loadPatronStatusForUpdateTx(ctx context.Context, tx pgx.Tx, patronID string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `
		SELECT status FROM loans.patron_eligibility WHERE patron_id = $1 FOR UPDATE
	`, patronID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return status, err
}

func loadCopyStatusForUpdateTx(ctx context.Context, tx pgx.Tx, copyID string) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `
		SELECT status FROM loans.copy_availability WHERE copy_id = $1 FOR UPDATE
	`, copyID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return status, err
}

func countActiveLoansTx(ctx context.Context, tx pgx.Tx, patronID string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM loans.loans WHERE patron_id = $1 AND status = 'active'
	`, patronID).Scan(&count)
	return count, err
}

func saveLoanTx(ctx context.Context, tx pgx.Tx, id string, expectedVersion int64, l domain.Loan) error {
	if expectedVersion == 0 {
		tag, err := tx.Exec(ctx, `
			INSERT INTO loans.loans (
				loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, overdue_days, damaged, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 1)
			ON CONFLICT (loan_id) DO NOTHING
		`, id, l.PatronID, l.CopyID, string(l.Status), l.CheckedOutAt, l.DueAt, l.ReturnedAt, l.OverdueDays, l.Damaged)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == activeCopyLoanIndex {
				return domain.ErrCopyAlreadyCheckedOut
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE loans.loans
		SET status = $2, returned_at = $3, overdue_days = $4, damaged = $5, version = version + 1
		WHERE loan_id = $1 AND version = $6
	`, id, string(l.Status), l.ReturnedAt, l.OverdueDays, l.Damaged, expectedVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func upsertLoanViewTx(ctx context.Context, tx pgx.Tx, l domain.Loan, ver int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO loans.patron_loans (
			loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, overdue_days, damaged, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (loan_id) DO UPDATE SET
			status = EXCLUDED.status,
			returned_at = EXCLUDED.returned_at,
			overdue_days = EXCLUDED.overdue_days,
			damaged = EXCLUDED.damaged,
			version = EXCLUDED.version
	`, l.ID, l.PatronID, l.CopyID, string(l.Status), l.CheckedOutAt, l.DueAt, l.ReturnedAt, l.OverdueDays, l.Damaged, ver)
	return err
}

func publishOutboundTx(ctx context.Context, tx pgx.Tx, pub outbox.Publisher, emitted []any) error {
	obs, _ := cqrs.ObservabilityFromContext(ctx)
	for _, ev := range emitted {
		var (
			topic   string
			aclName string
			msgType string
			pb      proto.Message
		)
		switch e := ev.(type) {
		case eventsv1.CopyCheckedOut:
			topic = public.TopicCopyCheckedOut
			aclName = "CopyCheckedOut Outbound ACL"
			msgType = "loans.integration.copy_checked_out.v1"
			pb = &pubv1.CopyCheckedOut{
				LoanId:       e.LoanID,
				PatronId:     e.PatronID,
				CopyId:       e.CopyID,
				CheckedOutAt: protohelp.ProtoFromTime(e.CheckedOutAt),
				DueAt:        protohelp.ProtoFromTime(e.DueAt),
			}
		case eventsv1.CopyReturned:
			topic = public.TopicCopyReturned
			aclName = "CopyReturned Outbound ACL"
			msgType = "loans.integration.copy_returned.v1"
			pb = &pubv1.CopyReturned{
				LoanId:      e.LoanID,
				PatronId:    e.PatronID,
				CopyId:      e.CopyID,
				DueAt:       protohelp.ProtoFromTime(e.DueAt),
				ReturnedAt:  protohelp.ProtoFromTime(e.ReturnedAt),
				OverdueDays: e.OverdueDays,
				Damaged:     e.Damaged,
			}
		default:
			return fmt.Errorf("unhandled loans outbound event %T", ev)
		}

		payload, err := proto.Marshal(pb)
		if err != nil {
			return fmt.Errorf("marshal outbound %s: %w", msgType, err)
		}
		eventID := uuid.NewString()
		env := messaging.Envelope{
			Kind:        messaging.KindEvent,
			Scope:       messaging.ScopeContract,
			Type:        msgType,
			BC:          "loans",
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
		if err := pub.Publish(ctx, tx, topic, msg, "loans", aclName); err != nil {
			return fmt.Errorf("publish outbound %s: %w", msgType, err)
		}
	}
	return nil
}

// LoanRow represents a read-model row from loans.patron_loans.
type LoanRow struct {
	LoanID       string
	PatronID     string
	CopyID       string
	Status       string
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   *time.Time
	OverdueDays  int64
	Damaged      bool
	Version      int64
}
