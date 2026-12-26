package cqrs

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/clinic-queue/backend/internal/component/consultation/domain"
	"github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/consultation/public/commands"
)

// HandlerDeps holds dependencies for consultation command handlers.
type HandlerDeps struct {
	Pool             *pgxpool.Pool
	ConsultationRepo *cqrspostgres.EventRepository[any]
	SnapshotStore    snapshot.Store
	Crypto           *persistence.CryptoDeps
	CachingKeyring   *kek.CachingKeyring
}

func RegisterConsultationCommands(bus *command.Bus, deps HandlerDeps) error {
	if err := command.Register(bus, command.Func[commands.OpenConsultationV1](func(ctx context.Context, cmd commands.OpenConsultationV1) error {
		return handleOpenConsultation(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.RecordConsultationV1](func(ctx context.Context, cmd commands.RecordConsultationV1) error {
		return handleRecordConsultation(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.EraseConsultationDataV1](func(ctx context.Context, cmd commands.EraseConsultationDataV1) error {
		return handleEraseConsultationData(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	return command.Register(bus, command.Func[commands.DestroyPatientKeyV1](func(ctx context.Context, cmd commands.DestroyPatientKeyV1) error {
		return handleDestroyPatientKey(ctx, deps, cmd)
	}))
}

func foldEvents[S any](initial func(string) S, evolve func(S, any) S, id string, events []any) S {
	state := initial(id)
	for _, ev := range events {
		state = evolve(state, ev)
	}
	return state
}

func nowIfZero(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}

func handleOpenConsultation(ctx context.Context, deps HandlerDeps, cmd commands.OpenConsultationV1) error {
	cid := cmd.ConsultationID.String()
	pid := cmd.PatientID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		// Serialize OpenConsultation against concurrent DestroyPatientKey for the same patient.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('consultation.patient:' || $1))`, pid); err != nil {
			return err
		}
		destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.KeyScopePatient, pid)
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrPatientErased
		}

		if _, err := deps.Crypto.KeyStore.GetActiveKey(ctx, tx, persistence.KeyScopePatient, pid); err != nil {
			if !errors.Is(err, encryption.ErrKeyNotFound) {
				return err
			}
			if _, err := deps.Crypto.KeyStore.CreateKey(ctx, tx, persistence.KeyScopePatient, pid); err != nil {
				if errors.Is(err, encryption.ErrKeyDestroyed) {
					return domain.ErrPatientErased
				}
				if !errors.Is(err, encryption.ErrKeyExists) {
					return err
				}
			}
		}

		events, ver, err := deps.ConsultationRepo.LoadTx(ctx, tx, cid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.ConsultationInitial, domain.ConsultationEvolve, cid, events)
		newEvents, err := domain.DecideOpenConsultation(state, domain.OpenConsultationCommand{
			ConsultationID: cmd.ConsultationID,
			EntryID:        cmd.EntryID,
			PatientID:      cmd.PatientID,
			Room:           cmd.Room,
			TriageReason:   cmd.TriageReason,
			OpenedAt:       nowIfZero(cmd.OpenedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.ConsultationRepo.AppendTx(ctx, tx, cid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.ConsultationState { return state }, domain.ConsultationEvolve, cid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeConsultation, cid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleRecordConsultation(ctx context.Context, deps HandlerDeps, cmd commands.RecordConsultationV1) error {
	cid := cmd.ConsultationID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.ConsultationRepo.LoadTx(ctx, tx, cid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.ConsultationInitial, domain.ConsultationEvolve, cid, events)
		if state.Status == domain.ConsultationStatusNone {
			return domain.ErrConsultationNotFound
		}
		if state.Status == domain.ConsultationStatusErased {
			return domain.ErrPatientErased
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('consultation.patient:' || $1))`, state.PatientID.String()); err != nil {
			return err
		}
		destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.KeyScopePatient, state.PatientID.String())
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrPatientErased
		}

		newEvents, err := domain.DecideRecordConsultation(state, domain.RecordConsultationCommand{
			ConsultationID:   cmd.ConsultationID,
			ClinicianID:      cmd.ClinicianID,
			ClinicalNotes:    cmd.ClinicalNotes,
			DiagnosisSummary: cmd.DiagnosisSummary,
			RecordedAt:       nowIfZero(cmd.RecordedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.ConsultationRepo.AppendTx(ctx, tx, cid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.ConsultationState { return state }, domain.ConsultationEvolve, cid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeConsultation, cid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleEraseConsultationData(ctx context.Context, deps HandlerDeps, cmd commands.EraseConsultationDataV1) error {
	cid := cmd.ConsultationID.String()
	erasedAt := nowIfZero(cmd.ErasedAt)

	var pid string
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.ConsultationRepo.LoadTx(ctx, tx, cid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.ConsultationInitial, domain.ConsultationEvolve, cid, events)
		newEvents, err := domain.DecideEraseConsultationData(state, domain.EraseConsultationDataCommand{
			ConsultationID: cmd.ConsultationID,
			Reason:         cmd.Reason,
			ErasedAt:       erasedAt,
		})
		if err != nil {
			return err
		}
		pid = state.PatientID.String()
		if len(newEvents) > 0 {
			if err := deps.ConsultationRepo.AppendTx(ctx, tx, cid, ver, newEvents); err != nil {
				return err
			}
		}
		if deps.SnapshotStore != nil {
			if err := deps.SnapshotStore.Delete(ctx, tx, persistence.StreamTypeConsultation, cid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('consultation.patient:' || $1))`, pid); err != nil {
			return err
		}
		return deps.Crypto.KeyStore.DestroyKeys(ctx, tx, persistence.KeyScopePatient, pid)
	})
	if err == nil && deps.CachingKeyring != nil {
		deps.CachingKeyring.Invalidate()
	}
	return err
}

func handleDestroyPatientKey(ctx context.Context, deps HandlerDeps, cmd commands.DestroyPatientKeyV1) error {
	pid := cmd.PatientID.String()
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		// Serialize DestroyPatientKey against concurrent OpenConsultation for the same patient.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('consultation.patient:' || $1))`, pid); err != nil {
			return err
		}
		return deps.Crypto.KeyStore.DestroyKeys(ctx, tx, persistence.KeyScopePatient, pid)
	})
	if err == nil && deps.CachingKeyring != nil {
		deps.CachingKeyring.Invalidate()
	}
	return err
}
