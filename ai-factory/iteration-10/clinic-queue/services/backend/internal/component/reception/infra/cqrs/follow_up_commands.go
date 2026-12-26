package cqrs

import (
	"context"
	"errors"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/reception/public/commands"
)

func handleScheduleFollowUp(ctx context.Context, deps HandlerDeps, cmd commands.ScheduleFollowUpV1) error {
	fid := cmd.FollowUpID.String()
	pid := cmd.PatientID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		// Validate domain inputs first so bad requests fail cleanly with 422 before lookup.
		events, ver, err := deps.FollowUpRepo.LoadTx(ctx, tx, fid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.FollowUpInitial, domain.FollowUpEvolve, fid, events)
		newEvents, err := domain.DecideScheduleFollowUp(state, domain.ScheduleFollowUpCommand{
			FollowUpID:   cmd.FollowUpID,
			PatientID:    cmd.PatientID,
			ScheduledFor: cmd.ScheduledFor,
			Reason:       cmd.Reason,
			CreatedAt:    nowIfZero(cmd.CreatedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}

		// Lock patient directory row to serialize against concurrent ErasePatient; never call CreateKey.
		var erased bool
		err = tx.QueryRow(ctx, `SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPatientNotFound
		}
		if err != nil {
			return err
		}
		if erased {
			return domain.ErrPatientErased
		}
		destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.KeyScopePatient, pid)
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrPatientErased
		}

		if err := deps.FollowUpRepo.AppendTx(ctx, tx, fid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.FollowUpState { return state }, domain.FollowUpEvolve, fid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeFollowUp, fid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleCancelFollowUp(ctx context.Context, deps HandlerDeps, cmd commands.CancelFollowUpV1) error {
	fid := cmd.FollowUpID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.FollowUpRepo.LoadTx(ctx, tx, fid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.FollowUpInitial, domain.FollowUpEvolve, fid, events)
		newEvents, err := domain.DecideCancelFollowUp(state, domain.CancelFollowUpCommand{
			FollowUpID:  cmd.FollowUpID,
			Reason:      cmd.Reason,
			CancelledAt: nowIfZero(cmd.CancelledAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.FollowUpRepo.AppendTx(ctx, tx, fid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.FollowUpState { return state }, domain.FollowUpEvolve, fid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeFollowUp, fid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}
