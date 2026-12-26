package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qryv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

// KioskHandlers wires KioskCredential command and query handlers.
type KioskHandlers struct {
	pool    *pgxpool.Pool
	repo    *cqrspostgres.EventRepository[any]
	adapter persistence.Adapter[domain.KioskCredential, any]
}

// NewKioskHandlers constructs KioskHandlers.
func NewKioskHandlers(
	pool *pgxpool.Pool,
	repo *cqrspostgres.EventRepository[any],
	adapter persistence.Adapter[domain.KioskCredential, any],
) *KioskHandlers {
	return &KioskHandlers{
		pool:    pool,
		repo:    repo,
		adapter: adapter,
	}
}

// HandleIssueKioskCredential checks patient existence/erasure under row lock, then issues a hashed credential.
func (h *KioskHandlers) HandleIssueKioskCredential(ctx context.Context, cmd *cmdv1.IssueKioskCredential) error {
	credID, err := uuid.Parse(cmd.GetCredentialId())
	if err != nil || credID == uuid.Nil() {
		return domain.ErrInvalidPatientDetails
	}
	patientID, err := uuid.Parse(cmd.GetPatientId())
	if err != nil || patientID == uuid.Nil() || cmd.GetToken() == "" {
		return domain.ErrInvalidPatientDetails
	}
	if cmd.GetExpiresAt() == nil || !cmd.GetExpiresAt().IsValid() {
		return domain.ErrInvalidExpiry
	}
	issuedAt := tsOrNow(cmd.GetIssuedAt())
	expiresAt := cmd.GetExpiresAt().AsTime().UTC()
	tokenHash := domain.HashKioskToken(cmd.GetToken())

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var erased bool
		patientExists := true
		qErr := tx.QueryRow(ctx, `
			SELECT erased FROM reception.patient_profiles WHERE patient_id = $1 FOR UPDATE
		`, patientID.String()).Scan(&erased)
		if errors.Is(qErr, pgx.ErrNoRows) {
			patientExists = false
		} else if qErr != nil {
			return fmt.Errorf("lock patient_profiles: %w", qErr)
		}

		streamID := credID.String()
		events, ver, err := h.repo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load kiosk credential stream: %w", err)
		}
		state := domain.InitialKioskCredential(streamID)
		for _, ev := range events {
			state = domain.EvolveKioskCredential(state, ev)
		}
		newEvents, err := domain.DecideIssueKioskCredential(state, domain.IssueKioskCredential{
			CredentialID:  credID,
			PatientID:     patientID,
			TokenHash:     tokenHash,
			ExpiresAt:     expiresAt,
			IssuedAt:      issuedAt,
			PatientExists: patientExists,
			PatientErased: erased,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		return h.repo.AppendTx(ctx, tx, streamID, ver, newEvents)
	})
}

// HandleVerifyKioskCredential validates the presented kiosk token hash in constant time.
func (h *KioskHandlers) HandleVerifyKioskCredential(ctx context.Context, cmd *cmdv1.VerifyKioskCredential) error {
	credID, err := uuid.Parse(cmd.GetCredentialId())
	if err != nil || credID == uuid.Nil() {
		return domain.ErrCredentialNotFound
	}
	handler, err := persistence.NewCommandHandler(
		h.adapter,
		func(c *cmdv1.VerifyKioskCredential) string { return c.GetCredentialId() },
		func(state domain.KioskCredential, c *cmdv1.VerifyKioskCredential) ([]any, error) {
			return domain.DecideVerifyKioskCredential(state, domain.VerifyKioskCredential{
				CredentialID:       credID,
				PresentedTokenHash: domain.HashKioskToken(c.GetToken()),
				VerifiedAt:         tsOrNow(c.GetVerifiedAt()),
			})
		},
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleRevokeKioskCredential revokes a kiosk credential (public command).
func (h *KioskHandlers) HandleRevokeKioskCredential(ctx context.Context, cmd *cmdv1.RevokeKioskCredential) error {
	credID, err := uuid.Parse(cmd.GetCredentialId())
	if err != nil || credID == uuid.Nil() {
		return domain.ErrCredentialNotFound
	}
	return h.HandleRevokeDomain(ctx, domain.RevokeKioskCredential{
		CredentialID: credID,
		RevokedAt:    tsOrNow(cmd.GetRevokedAt()),
	})
}

// HandleRevokeDomain revokes a kiosk credential from an intra-BC policy command.
func (h *KioskHandlers) HandleRevokeDomain(ctx context.Context, cmd domain.RevokeKioskCredential) error {
	handler, err := persistence.NewCommandHandler(
		h.adapter,
		func(c domain.RevokeKioskCredential) string { return c.CredentialID.String() },
		domain.DecideRevokeKioskCredential,
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleGetKioskCredential fetches non-secret kiosk credential metadata.
func (h *KioskHandlers) HandleGetKioskCredential(ctx context.Context, q *qryv1.GetKioskCredential) (*qryv1.KioskCredentialView, error) {
	credID, err := uuid.Parse(q.GetCredentialId())
	if err != nil || credID == uuid.Nil() {
		return nil, public.ErrNotFound
	}
	var view *qryv1.KioskCredentialView
	err = cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var (
			id         string
			patientID  string
			status     string
			expiresAt  time.Time
			issuedAt   time.Time
			verifiedAt *time.Time
			revokedAt  *time.Time
		)
		qErr := tx.QueryRow(ctx, `
			SELECT credential_id, patient_id, status, expires_at, issued_at, verified_at, revoked_at
			FROM reception.kiosk_credentials
			WHERE credential_id = $1
		`, credID.String()).Scan(&id, &patientID, &status, &expiresAt, &issuedAt, &verifiedAt, &revokedAt)
		if errors.Is(qErr, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if qErr != nil {
			return fmt.Errorf("query kiosk_credentials: %w", qErr)
		}
		res := &qryv1.KioskCredentialView{
			CredentialId: id,
			PatientId:    patientID,
			Status:       status,
			ExpiresAt:    timestamppb.New(expiresAt.UTC()),
			IssuedAt:     timestamppb.New(issuedAt.UTC()),
		}
		if verifiedAt != nil {
			res.VerifiedAt = timestamppb.New(verifiedAt.UTC())
		}
		if revokedAt != nil {
			res.RevokedAt = timestamppb.New(revokedAt.UTC())
		}
		view = res
		return nil
	})
	return view, err
}

// ListActiveCredentialIDs returns active credential IDs for a patient (used by KioskErasurePolicy reactor).
func ListActiveCredentialIDs(ctx context.Context, pool *pgxpool.Pool, patientID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT credential_id FROM reception.kiosk_credentials
			WHERE patient_id = $1 AND status = $2
		`, patientID.String(), domain.CredentialStatusActive)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			id, err := uuid.Parse(raw)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	return ids, err
}
