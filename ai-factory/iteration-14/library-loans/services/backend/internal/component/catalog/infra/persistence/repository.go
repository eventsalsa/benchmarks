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

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
	pubv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// NewAdapter builds the transactional State-Based persistence adapter for catalog Copy.
func NewAdapter(rwDB schemaiso.TxBeginner, pub outbox.Publisher) persistence.Adapter[domain.Copy, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Copy) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadCopyForUpdateTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialCopy(id), 0
			} else if err != nil {
				return err
			}

			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}

			next := state
			for _, ev := range emitted {
				next = domain.EvolveCopy(next, ev)
			}

			if err := saveCopyTx(txCtx, tx, id, ver, next); err != nil {
				return err
			}
			if err := upsertCopyViewTx(txCtx, tx, next, ver+1); err != nil {
				return err
			}
			return publishOutboundTx(txCtx, tx, pub, emitted)
		})
	})
}

func loadCopyForUpdateTx(ctx context.Context, tx pgx.Tx, id string) (domain.Copy, int64, error) {
	var (
		c      domain.Copy
		ver    int64
		status string
	)
	err := tx.QueryRow(ctx, `
		SELECT copy_id, isbn, title, author, branch, status, current_loan_id, reason, registered_at, updated_at, version
		FROM catalog.copies
		WHERE copy_id = $1
		FOR UPDATE
	`, id).Scan(
		&c.ID, &c.ISBN, &c.Title, &c.Author, &c.Branch,
		&status, &c.CurrentLoanID, &c.Reason, &c.RegisteredAt, &c.UpdatedAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Copy{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Copy{}, 0, err
	}
	c.Status = domain.Status(status)
	return c, ver, nil
}

func saveCopyTx(ctx context.Context, tx pgx.Tx, id string, expectedVersion int64, c domain.Copy) error {
	if expectedVersion == 0 {
		tag, err := tx.Exec(ctx, `
			INSERT INTO catalog.copies (
				copy_id, isbn, title, author, branch, status, current_loan_id, reason, registered_at, updated_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1)
			ON CONFLICT (copy_id) DO NOTHING
		`, id, c.ISBN, c.Title, c.Author, c.Branch, string(c.Status), c.CurrentLoanID, c.Reason, c.RegisteredAt, c.UpdatedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE catalog.copies
		SET status = $2, current_loan_id = $3, reason = $4, updated_at = $5, version = version + 1
		WHERE copy_id = $1 AND version = $6
	`, id, string(c.Status), c.CurrentLoanID, c.Reason, c.UpdatedAt, expectedVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func upsertCopyViewTx(ctx context.Context, tx pgx.Tx, c domain.Copy, ver int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO catalog.catalog_copies (
			copy_id, isbn, title, author, branch, status, current_loan_id, reason, registered_at, updated_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (copy_id) DO UPDATE SET
			status = EXCLUDED.status,
			current_loan_id = EXCLUDED.current_loan_id,
			reason = EXCLUDED.reason,
			updated_at = EXCLUDED.updated_at,
			version = EXCLUDED.version
	`, c.ID, c.ISBN, c.Title, c.Author, c.Branch, string(c.Status), c.CurrentLoanID, c.Reason, c.RegisteredAt, c.UpdatedAt, ver)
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
		case eventsv1.CopyRegistered:
			topic = public.TopicCopyRegistered
			aclName = "CopyRegistered Outbound ACL"
			msgType = "catalog.integration.copy_registered.v1"
			pb = &pubv1.CopyRegistered{
				CopyId:       e.CopyID,
				Isbn:         e.ISBN,
				Title:        e.Title,
				Author:       e.Author,
				Branch:       e.Branch,
				RegisteredAt: protohelp.ProtoFromTime(e.RegisteredAt),
			}
		case eventsv1.CopyCheckedOut:
			topic = public.TopicCopyAvailabilityChanged
			aclName = "CopyAvailability Outbound ACL"
			msgType = "catalog.integration.copy_availability_changed.v1"
			loanID := e.LoanID
			pb = &pubv1.CopyAvailabilityChanged{
				CopyId:     e.CopyID,
				Status:     string(domain.StatusCheckedOut),
				LoanId:     &loanID,
				OccurredAt: protohelp.ProtoFromTime(e.OccurredAt),
			}
		case eventsv1.CopyRestocked:
			topic = public.TopicCopyAvailabilityChanged
			aclName = "CopyAvailability Outbound ACL"
			msgType = "catalog.integration.copy_availability_changed.v1"
			loanID := e.LoanID
			pb = &pubv1.CopyAvailabilityChanged{
				CopyId:     e.CopyID,
				Status:     string(domain.StatusAvailable),
				LoanId:     &loanID,
				OccurredAt: protohelp.ProtoFromTime(e.OccurredAt),
			}
		case eventsv1.CopyQuarantined:
			topic = public.TopicCopyAvailabilityChanged
			aclName = "CopyAvailability Outbound ACL"
			msgType = "catalog.integration.copy_availability_changed.v1"
			reason := e.Reason
			pb = &pubv1.CopyAvailabilityChanged{
				CopyId:     e.CopyID,
				Status:     string(domain.StatusQuarantined),
				LoanId:     e.LoanID,
				Reason:     &reason,
				OccurredAt: protohelp.ProtoFromTime(e.OccurredAt),
			}
		case eventsv1.CopyReleasedFromQuarantine:
			topic = public.TopicCopyAvailabilityChanged
			aclName = "CopyAvailability Outbound ACL"
			msgType = "catalog.integration.copy_availability_changed.v1"
			pb = &pubv1.CopyAvailabilityChanged{
				CopyId:     e.CopyID,
				Status:     string(domain.StatusAvailable),
				OccurredAt: protohelp.ProtoFromTime(e.OccurredAt),
			}
		case eventsv1.CopyRetired:
			topic = public.TopicCopyAvailabilityChanged
			aclName = "CopyAvailability Outbound ACL"
			msgType = "catalog.integration.copy_availability_changed.v1"
			reason := e.Reason
			pb = &pubv1.CopyAvailabilityChanged{
				CopyId:     e.CopyID,
				Status:     string(domain.StatusRetired),
				Reason:     &reason,
				OccurredAt: protohelp.ProtoFromTime(e.OccurredAt),
			}
		default:
			return fmt.Errorf("unhandled catalog outbound event %T", ev)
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
			BC:          "catalog",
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
		if err := pub.Publish(ctx, tx, topic, msg, "catalog", aclName); err != nil {
			return fmt.Errorf("publish outbound %s: %w", msgType, err)
		}
	}
	return nil
}

// CopyRow represents a read-model row from catalog.catalog_copies.
type CopyRow struct {
	CopyID        string
	ISBN          string
	Title         string
	Author        string
	Branch        string
	Status        string
	CurrentLoanID *string
	Reason        *string
	RegisteredAt  time.Time
	UpdatedAt     time.Time
	Version       int64
}
