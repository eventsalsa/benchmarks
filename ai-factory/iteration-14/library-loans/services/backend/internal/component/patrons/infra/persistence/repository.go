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

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
	pubv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/outbox"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

const (
	pgUniqueViolation = "23505"
	emailBidxIndex    = "idx_patrons_email_bidx_active"
)

// NewAdapter builds the transactional State-Based persistence adapter for Patron.
// Every command commits aggregate state, encryption key lifecycle, inline patron_profiles projection,
// and non-PII outbound integration contracts in a single explicit pgx.Tx.
func NewAdapter(rwDB schemaiso.TxBeginner, crypto *Crypto, pub outbox.Publisher) persistence.Adapter[domain.Patron, any] {
	return newAdapter(rwDB, crypto, pub)
}

// NewStatusAdapter builds a least-privilege adapter for non-PII status-only worker commands
// (e.g. policy-driven SuspendPatronForUnpaidFines) without requiring encryption keys.
func NewStatusAdapter(rwDB schemaiso.TxBeginner, pub outbox.Publisher) persistence.Adapter[domain.Patron, any] {
	return newAdapter(rwDB, nil, pub)
}

func newAdapter(rwDB schemaiso.TxBeginner, crypto *Crypto, pub outbox.Publisher) persistence.Adapter[domain.Patron, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Patron) ([]any, error)) error {
		return schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadPatronForUpdateTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialPatron(id), 0
			} else if err != nil {
				return err
			}

			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}

			next := state
			for _, ev := range emitted {
				next = domain.EvolvePatron(next, ev)
			}

			if err := applyEventsTx(txCtx, tx, crypto, id, ver, next, emitted); err != nil {
				return err
			}

			return publishOutboundTx(txCtx, tx, pub, emitted)
		})
	})
}

func loadPatronForUpdateTx(ctx context.Context, tx pgx.Tx, id string) (domain.Patron, int64, error) {
	var (
		p      domain.Patron
		ver    int64
		status string
	)
	err := tx.QueryRow(ctx, `
		SELECT patron_id, full_name, status, suspension_reason, registered_at, updated_at, version
		FROM patrons.patrons
		WHERE patron_id = $1
		FOR UPDATE
	`, id).Scan(&p.ID, &p.FullName, &status, &p.SuspensionReason, &p.RegisteredAt, &p.UpdatedAt, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Patron{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Patron{}, 0, err
	}
	p.Status = domain.Status(status)
	return p, ver, nil
}

func applyEventsTx(
	ctx context.Context,
	tx pgx.Tx,
	crypto *Crypto,
	id string,
	expectedVersion int64,
	next domain.Patron,
	emitted []any,
) error {
	last := emitted[len(emitted)-1]
	newVer := expectedVersion + 1

	switch ev := last.(type) {
	case eventsv1.PatronRegistered:
		if crypto == nil {
			return errors.New("patrons crypto required for PatronRegistered")
		}
		emailCT, phoneCT, addrCT, err := crypto.encryptFields(ctx, tx, id, ev.Email, ev.Phone, ev.Address, true)
		if err != nil {
			return err
		}
		bidx := crypto.HashEmail(ev.Email)
		tag, err := tx.Exec(ctx, `
			INSERT INTO patrons.patrons (
				patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
				email_bidx, status, suspension_reason, registered_at, updated_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1)
			ON CONFLICT (patron_id) DO NOTHING
		`, id, next.FullName, emailCT, phoneCT, addrCT, bidx, string(next.Status), next.SuspensionReason, next.RegisteredAt, next.UpdatedAt)
		if err != nil {
			if isEmailUniqueViolation(err) {
				return domain.ErrDuplicatePatronEmail
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return upsertProfileTx(ctx, tx, next, emailCT, phoneCT, addrCT, 1)

	case eventsv1.PatronContactUpdated:
		if crypto == nil {
			return errors.New("patrons crypto required for PatronContactUpdated")
		}
		emailCT, phoneCT, addrCT, err := crypto.encryptFields(ctx, tx, id, ev.Email, ev.Phone, ev.Address, false)
		if err != nil {
			return err
		}
		bidx := crypto.HashEmail(ev.Email)
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET full_name = $2, email_ciphertext = $3, phone_ciphertext = $4,
			    address_ciphertext = $5, email_bidx = $6, updated_at = $7, version = version + 1
			WHERE patron_id = $1 AND version = $8
		`, id, next.FullName, emailCT, phoneCT, addrCT, bidx, next.UpdatedAt, expectedVersion)
		if err != nil {
			if isEmailUniqueViolation(err) {
				return domain.ErrDuplicatePatronEmail
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return upsertProfileTx(ctx, tx, next, emailCT, phoneCT, addrCT, newVer)

	case eventsv1.PatronSuspended, eventsv1.PatronReinstated:
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET status = $2, suspension_reason = $3, updated_at = $4, version = version + 1
			WHERE patron_id = $1 AND version = $5
		`, id, string(next.Status), next.SuspensionReason, next.UpdatedAt, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_profiles
			SET status = $2, suspension_reason = $3, updated_at = $4, version = $5
			WHERE patron_id = $1
		`, id, string(next.Status), next.SuspensionReason, next.UpdatedAt, newVer)
		return err

	case eventsv1.SuspensionOverridden:
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET status = $2, suspension_reason = '',
			    last_override_reason = $3, last_overridden_by = $4, last_overridden_at = $5,
			    updated_at = $6, version = version + 1
			WHERE patron_id = $1 AND version = $7
		`, id, string(next.Status), next.LastOverrideReason, next.LastOverriddenBy, next.LastOverriddenAt, next.UpdatedAt, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_profiles
			SET status = $2, suspension_reason = '',
			    last_override_reason = $3, last_overridden_by = $4, last_overridden_at = $5,
			    updated_at = $6, version = $7
			WHERE patron_id = $1
		`, id, string(next.Status), next.LastOverrideReason, next.LastOverriddenBy, next.LastOverriddenAt, next.UpdatedAt, newVer)
		return err

	case eventsv1.PatronDataErased:
		if crypto == nil {
			return errors.New("patrons crypto required for PatronDataErased")
		}
		if err := crypto.KeyStore.DestroyKeys(ctx, tx, PatronPIIScope, id); err != nil {
			return fmt.Errorf("destroy patron DEK: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET email_ciphertext = NULL, phone_ciphertext = NULL, address_ciphertext = NULL,
			    email_bidx = NULL, status = 'erased', suspension_reason = '',
			    updated_at = $2, version = version + 1
			WHERE patron_id = $1 AND version = $3
		`, id, next.UpdatedAt, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_profiles
			SET email_ciphertext = NULL, phone_ciphertext = NULL, address_ciphertext = NULL,
			    status = 'erased', suspension_reason = '', updated_at = $2, version = $3
			WHERE patron_id = $1
		`, id, next.UpdatedAt, newVer)
		return err

	default:
		return fmt.Errorf("unsupported patron event %T", last)
	}
}

func upsertProfileTx(ctx context.Context, tx pgx.Tx, p domain.Patron, emailCT, phoneCT, addrCT []byte, ver int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO patrons.patron_profiles (
			patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
			status, suspension_reason, registered_at, updated_at, version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (patron_id) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			email_ciphertext = EXCLUDED.email_ciphertext,
			phone_ciphertext = EXCLUDED.phone_ciphertext,
			address_ciphertext = EXCLUDED.address_ciphertext,
			status = EXCLUDED.status,
			suspension_reason = EXCLUDED.suspension_reason,
			updated_at = EXCLUDED.updated_at,
			version = EXCLUDED.version
	`, p.ID, p.FullName, emailCT, phoneCT, addrCT, string(p.Status), p.SuspensionReason, p.RegisteredAt, p.UpdatedAt, ver)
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
		case eventsv1.PatronRegistered:
			topic = public.TopicPatronRegistered
			aclName = "PatronRegistered Outbound ACL"
			msgType = "patrons.integration.patron_registered.v1"
			pb = &pubv1.PatronRegistered{
				PatronId:     e.PatronID,
				RegisteredAt: protohelp.ProtoFromTime(e.RegisteredAt),
			}
		case eventsv1.PatronSuspended:
			topic = public.TopicPatronSuspended
			aclName = "PatronSuspended Outbound ACL"
			msgType = "patrons.integration.patron_suspended.v1"
			pb = &pubv1.PatronSuspended{
				PatronId:    e.PatronID,
				Reason:      e.Reason,
				SuspendedAt: protohelp.ProtoFromTime(e.SuspendedAt),
			}
		case eventsv1.PatronReinstated:
			topic = public.TopicPatronReinstated
			aclName = "PatronReinstated Outbound ACL"
			msgType = "patrons.integration.patron_reinstated.v1"
			pb = &pubv1.PatronReinstated{
				PatronId:     e.PatronID,
				ReinstatedAt: protohelp.ProtoFromTime(e.ReinstatedAt),
			}
		case eventsv1.SuspensionOverridden:
			topic = public.TopicPatronReinstated
			aclName = "SuspensionOverridden Outbound ACL"
			msgType = "patrons.integration.patron_reinstated.v1"
			pb = &pubv1.PatronReinstated{
				PatronId:     e.PatronID,
				ReinstatedAt: protohelp.ProtoFromTime(e.OverriddenAt),
			}
		case eventsv1.PatronDataErased:
			topic = public.TopicPatronDataErased
			aclName = "PatronDataErased Outbound ACL"
			msgType = "patrons.integration.patron_data_erased.v1"
			pb = &pubv1.PatronDataErased{
				PatronId: e.PatronID,
				ErasedAt: protohelp.ProtoFromTime(e.ErasedAt),
			}
		case eventsv1.PatronContactUpdated:
			// Contact updates contain PII and are NOT published cross-context.
			continue
		default:
			return fmt.Errorf("unhandled patron outbound event %T", ev)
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
			BC:          "patrons",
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
		if err := pub.Publish(ctx, tx, topic, msg, "patrons", aclName); err != nil {
			return fmt.Errorf("publish outbound %s: %w", msgType, err)
		}
	}
	return nil
}

func isEmailUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return pgErr.ConstraintName == emailBidxIndex || pgErr.ConstraintName == ""
	}
	return false
}

// PatronProfileRow represents a read-model row decrypted on authorized read.
type PatronProfileRow struct {
	PatronID           string
	FullName           string
	Status             string
	Email              string
	Phone              *string
	Address            *string
	SuspensionReason   string
	LastOverrideReason *string
	LastOverriddenBy   *string
	LastOverriddenAt   *time.Time
	RegisteredAt       time.Time
	UpdatedAt          time.Time
	Version            int64
}
