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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	"github.com/clinic-queue/backend/internal/component/reception/public/commands"
)

// HandlerDeps holds dependencies for reception command handlers.
type HandlerDeps struct {
	Pool           *pgxpool.Pool
	PatientRepo    *cqrspostgres.EventRepository[any]
	QueueEntryRepo *cqrspostgres.EventRepository[any]
	KioskCredRepo  *cqrspostgres.EventRepository[any]
	FollowUpRepo   *cqrspostgres.EventRepository[any]
	SnapshotStore  snapshot.Store
	Crypto         *persistence.CryptoDeps
	CachingKeyring *kek.CachingKeyring
}

func isConstraintViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

func RegisterPatientCommands(bus *command.Bus, deps HandlerDeps) error {
	if err := command.Register(bus, command.Func[commands.RegisterPatientV1](func(ctx context.Context, cmd commands.RegisterPatientV1) error {
		return handleRegisterPatient(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.ErasePatientV1](func(ctx context.Context, cmd commands.ErasePatientV1) error {
		return handleErasePatient(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.CheckInPatientV1](func(ctx context.Context, cmd commands.CheckInPatientV1) error {
		return handleCheckInPatient(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.CallPatientV1](func(ctx context.Context, cmd commands.CallPatientV1) error {
		return handleCallPatient(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.CancelQueueEntryV1](func(ctx context.Context, cmd commands.CancelQueueEntryV1) error {
		return handleCancelQueueEntry(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.MarkNoShowV1](func(ctx context.Context, cmd commands.MarkNoShowV1) error {
		return handleMarkNoShow(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.CompleteQueueEntryV1](func(ctx context.Context, cmd commands.CompleteQueueEntryV1) error {
		return handleCompleteQueueEntry(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.IssueKioskCredentialV1](func(ctx context.Context, cmd commands.IssueKioskCredentialV1) error {
		return handleIssueKioskCredential(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.RotateKioskCredentialV1](func(ctx context.Context, cmd commands.RotateKioskCredentialV1) error {
		return handleRotateKioskCredential(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.RevokeKioskCredentialV1](func(ctx context.Context, cmd commands.RevokeKioskCredentialV1) error {
		return handleRevokeKioskCredential(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	if err := command.Register(bus, command.Func[commands.ScheduleFollowUpV1](func(ctx context.Context, cmd commands.ScheduleFollowUpV1) error {
		return handleScheduleFollowUp(ctx, deps, cmd)
	})); err != nil {
		return err
	}
	return command.Register(bus, command.Func[commands.CancelFollowUpV1](func(ctx context.Context, cmd commands.CancelFollowUpV1) error {
		return handleCancelFollowUp(ctx, deps, cmd)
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

func handleRegisterPatient(ctx context.Context, deps HandlerDeps, cmd commands.RegisterPatientV1) error {
	pid := cmd.PatientID.String()
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.KeyScopePatient, pid)
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrPatientErased
		}

		events, ver, err := deps.PatientRepo.LoadTx(ctx, tx, pid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.PatientInitial, domain.PatientEvolve, pid, events)
		newEvents, err := domain.DecideRegisterPatient(state, domain.RegisterPatientCommand{
			PatientID:    cmd.PatientID,
			FullName:     cmd.FullName,
			Email:        cmd.Email,
			Phone:        cmd.Phone,
			DateOfBirth:  cmd.DateOfBirth,
			RegisteredAt: nowIfZero(cmd.RegisteredAt),
		})
		if err != nil || len(newEvents) == 0 {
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

		if err := deps.PatientRepo.AppendTx(ctx, tx, pid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.PatientState { return state }, domain.PatientEvolve, pid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypePatient, pid, persistence.KeyScopePatient, pid, ver+int64(len(newEvents)), newState)
	})
	if isConstraintViolation(err, "patient_directory_email_bidx_key") {
		return domain.ErrDuplicateEmail
	}
	return err
}

func handleErasePatient(ctx context.Context, deps HandlerDeps, cmd commands.ErasePatientV1) error {
	pid := cmd.PatientID.String()
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var erased bool
		err := tx.QueryRow(ctx, `SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		events, ver, err := deps.PatientRepo.LoadTx(ctx, tx, pid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.PatientInitial, domain.PatientEvolve, pid, events)
		newEvents, err := domain.DecideErasePatient(state, domain.ErasePatientCommand{
			PatientID: cmd.PatientID,
			Reason:    cmd.Reason,
			ErasedAt:  nowIfZero(cmd.ErasedAt),
		})
		if err != nil {
			return err
		}
		if len(newEvents) > 0 {
			if err := deps.PatientRepo.AppendTx(ctx, tx, pid, ver, newEvents); err != nil {
				return err
			}
		}
		if err := deps.Crypto.KeyStore.DestroyKeys(ctx, tx, persistence.KeyScopePatient, pid); err != nil {
			return err
		}
		if deps.SnapshotStore != nil {
			if err := deps.SnapshotStore.Delete(ctx, tx, persistence.StreamTypePatient, pid); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && deps.CachingKeyring != nil {
		deps.CachingKeyring.Invalidate()
	}
	return err
}

func handleCheckInPatient(ctx context.Context, deps HandlerDeps, cmd commands.CheckInPatientV1) error {
	eid := cmd.EntryID.String()
	pid := cmd.PatientID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var erased bool
		err := tx.QueryRow(ctx, `SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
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

		events, ver, err := deps.QueueEntryRepo.LoadTx(ctx, tx, eid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.QueueEntryInitial, domain.QueueEntryEvolve, eid, events)
		newEvents, err := domain.DecideCheckInPatient(state, domain.CheckInPatientCommand{
			EntryID:      cmd.EntryID,
			PatientID:    cmd.PatientID,
			QueueNumber:  cmd.QueueNumber,
			TriageReason: cmd.TriageReason,
			Priority:     cmd.Priority,
			CheckedInAt:  nowIfZero(cmd.CheckedInAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.QueueEntryRepo.AppendTx(ctx, tx, eid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.QueueEntryState { return state }, domain.QueueEntryEvolve, eid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeQueueEntry, eid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleCallPatient(ctx context.Context, deps HandlerDeps, cmd commands.CallPatientV1) error {
	eid := cmd.EntryID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.QueueEntryRepo.LoadTx(ctx, tx, eid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.QueueEntryInitial, domain.QueueEntryEvolve, eid, events)
		newEvents, err := domain.DecideCallPatient(state, domain.CallPatientCommand{
			EntryID:  cmd.EntryID,
			Room:     cmd.Room,
			CalledAt: nowIfZero(cmd.CalledAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		// Lock patient directory row to serialize against concurrent ErasePatient.
		var erased bool
		err = tx.QueryRow(ctx, `SELECT erased FROM reception.patient_directory WHERE patient_id = $1 FOR UPDATE`, state.PatientID.String()).Scan(&erased)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPatientNotFound
		}
		if err != nil {
			return err
		}
		if erased {
			return domain.ErrPatientErased
		}
		destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.KeyScopePatient, state.PatientID.String())
		if err != nil {
			return err
		}
		if destroyed {
			return domain.ErrPatientErased
		}
		if err := deps.QueueEntryRepo.AppendTx(ctx, tx, eid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.QueueEntryState { return state }, domain.QueueEntryEvolve, eid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeQueueEntry, eid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleCancelQueueEntry(ctx context.Context, deps HandlerDeps, cmd commands.CancelQueueEntryV1) error {
	eid := cmd.EntryID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.QueueEntryRepo.LoadTx(ctx, tx, eid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.QueueEntryInitial, domain.QueueEntryEvolve, eid, events)
		newEvents, err := domain.DecideCancelQueueEntry(state, domain.CancelQueueEntryCommand{
			EntryID:     cmd.EntryID,
			Reason:      cmd.Reason,
			CancelledAt: nowIfZero(cmd.CancelledAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.QueueEntryRepo.AppendTx(ctx, tx, eid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.QueueEntryState { return state }, domain.QueueEntryEvolve, eid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeQueueEntry, eid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleMarkNoShow(ctx context.Context, deps HandlerDeps, cmd commands.MarkNoShowV1) error {
	eid := cmd.EntryID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.QueueEntryRepo.LoadTx(ctx, tx, eid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.QueueEntryInitial, domain.QueueEntryEvolve, eid, events)
		newEvents, err := domain.DecideMarkNoShow(state, domain.MarkNoShowCommand{
			EntryID:  cmd.EntryID,
			MarkedAt: nowIfZero(cmd.MarkedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.QueueEntryRepo.AppendTx(ctx, tx, eid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.QueueEntryState { return state }, domain.QueueEntryEvolve, eid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeQueueEntry, eid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleCompleteQueueEntry(ctx context.Context, deps HandlerDeps, cmd commands.CompleteQueueEntryV1) error {
	eid := cmd.EntryID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.QueueEntryRepo.LoadTx(ctx, tx, eid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.QueueEntryInitial, domain.QueueEntryEvolve, eid, events)
		newEvents, err := domain.DecideCompleteQueueEntry(state, domain.CompleteQueueEntryCommand{
			EntryID:        cmd.EntryID,
			ConsultationID: cmd.ConsultationID,
			CompletedAt:    nowIfZero(cmd.CompletedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.QueueEntryRepo.AppendTx(ctx, tx, eid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.QueueEntryState { return state }, domain.QueueEntryEvolve, eid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeQueueEntry, eid, persistence.KeyScopePatient, newState.PatientID.String(), ver+int64(len(newEvents)), newState)
	})
}

func handleIssueKioskCredential(ctx context.Context, deps HandlerDeps, cmd commands.IssueKioskCredentialV1) error {
	kid := cmd.CredentialID.String()
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.KioskCredRepo.LoadTx(ctx, tx, kid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.KioskCredentialInitial, domain.KioskCredentialEvolve, kid, events)
		newEvents, err := domain.DecideIssueKioskCredential(state, domain.IssueKioskCredentialCommand{
			CredentialID:   cmd.CredentialID,
			KioskLabel:     cmd.KioskLabel,
			SecretMaterial: cmd.SecretMaterial,
			KeyVersion:     1,
			IssuedAt:       nowIfZero(cmd.IssuedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if _, err := deps.Crypto.KeyStore.CreateKey(ctx, tx, persistence.KeyScopeKioskCredential, kid); err != nil {
			if !errors.Is(err, encryption.ErrKeyExists) {
				return err
			}
		}
		if err := deps.KioskCredRepo.AppendTx(ctx, tx, kid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.KioskCredentialState { return state }, domain.KioskCredentialEvolve, kid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeKioskCredential, kid, persistence.KeyScopeKioskCredential, kid, ver+int64(len(newEvents)), newState)
	})
	if isConstraintViolation(err, "kiosk_credentials_token_bidx_key") {
		return domain.ErrCredentialExists
	}
	return err
}

func handleRotateKioskCredential(ctx context.Context, deps HandlerDeps, cmd commands.RotateKioskCredentialV1) error {
	kid := cmd.CredentialID.String()
	err := cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.KioskCredRepo.LoadTx(ctx, tx, kid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.KioskCredentialInitial, domain.KioskCredentialEvolve, kid, events)
		// Validate domain invariants before rotating the DEK version.
		if _, err := domain.DecideRotateKioskCredential(state, domain.RotateKioskCredentialCommand{
			CredentialID:   cmd.CredentialID,
			SecretMaterial: cmd.SecretMaterial,
			KeyVersion:     state.KeyVersion + 1,
			RotatedAt:      nowIfZero(cmd.RotatedAt),
		}); err != nil {
			return err
		}
		key, err := deps.Crypto.KeyStore.RotateKey(ctx, tx, persistence.KeyScopeKioskCredential, kid)
		if err != nil {
			return err
		}
		newEvents, err := domain.DecideRotateKioskCredential(state, domain.RotateKioskCredentialCommand{
			CredentialID:   cmd.CredentialID,
			SecretMaterial: cmd.SecretMaterial,
			KeyVersion:     int64(key.KeyVersion),
			RotatedAt:      nowIfZero(cmd.RotatedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.KioskCredRepo.AppendTx(ctx, tx, kid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.KioskCredentialState { return state }, domain.KioskCredentialEvolve, kid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeKioskCredential, kid, persistence.KeyScopeKioskCredential, kid, ver+int64(len(newEvents)), newState)
	})
	if isConstraintViolation(err, "kiosk_credentials_token_bidx_key") {
		return domain.ErrCredentialExists
	}
	return err
}

func handleRevokeKioskCredential(ctx context.Context, deps HandlerDeps, cmd commands.RevokeKioskCredentialV1) error {
	kid := cmd.CredentialID.String()
	return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
		events, ver, err := deps.KioskCredRepo.LoadTx(ctx, tx, kid)
		if err != nil {
			return err
		}
		state := foldEvents(domain.KioskCredentialInitial, domain.KioskCredentialEvolve, kid, events)
		newEvents, err := domain.DecideRevokeKioskCredential(state, domain.RevokeKioskCredentialCommand{
			CredentialID: cmd.CredentialID,
			Reason:       cmd.Reason,
			RevokedAt:    nowIfZero(cmd.RevokedAt),
		})
		if err != nil || len(newEvents) == 0 {
			return err
		}
		if err := deps.KioskCredRepo.AppendTx(ctx, tx, kid, ver, newEvents); err != nil {
			return err
		}
		newState := foldEvents(func(string) domain.KioskCredentialState { return state }, domain.KioskCredentialEvolve, kid, newEvents)
		return persistence.SaveSnapshot(ctx, deps.Crypto, deps.SnapshotStore, tx, persistence.StreamTypeKioskCredential, kid, persistence.KeyScopeKioskCredential, kid, ver+int64(len(newEvents)), newState)
	})
}
