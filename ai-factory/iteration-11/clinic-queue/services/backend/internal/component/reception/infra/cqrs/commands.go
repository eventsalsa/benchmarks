package cqrs

import (
	"context"
	"errors"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/kek"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/projections"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	pubeventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

type cmdFn[C any] func(ctx context.Context, cmd C) error

func (f cmdFn[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

// OutboxPublisher writes reception integration contracts atomically within the command transaction.
type OutboxPublisher interface {
	PublishPatientCalled(ctx context.Context, tx pgx.Tx, ev *pubeventsv1.PatientCalled) error
	PublishPatientErased(ctx context.Context, tx pgx.Tx, ev *pubeventsv1.PatientErased) error
}

// CommandDeps groups dependencies for reception command handlers.
type CommandDeps struct {
	Pool            *pgxpool.Pool
	Store           *storepostgres.Store
	SnapshotStore   *snapshotpostgres.Store
	Codec           *persistence.EventCodec
	Crypto          *persistence.Crypto
	CachingKeyring  *kek.CachingKeyring
	PatientsProj    *projections.PatientsProjection
	QueueProj       *projections.QueueEntriesProjection
	CredentialsProj *projections.KioskCredentialsProjection
	Outbox          OutboxPublisher
}

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func loadPatient(ctx context.Context, tx pgx.Tx, deps CommandDeps, pid string) (domain.PatientState, int64, error) {
	evs, version, err := loadStream(ctx, tx, deps, persistence.StreamTypePatient, pid)
	if err != nil {
		return domain.PatientState{}, 0, err
	}
	s := domain.InitialPatient(pid)
	for _, ev := range evs {
		s = domain.EvolvePatient(s, ev)
	}
	return s, version, nil
}

func loadQueueEntry(ctx context.Context, tx pgx.Tx, deps CommandDeps, eid string) (domain.QueueEntryState, int64, error) {
	evs, version, err := loadStream(ctx, tx, deps, persistence.StreamTypeQueueEntry, eid)
	if err != nil {
		return domain.QueueEntryState{}, 0, err
	}
	s := domain.InitialQueueEntry(eid)
	for _, ev := range evs {
		s = domain.EvolveQueueEntry(s, ev)
	}
	return s, version, nil
}

func loadStream(ctx context.Context, tx pgx.Tx, deps CommandDeps, streamType, streamID string) ([]any, int64, error) {
	st, err := deps.Store.ReadStream(ctx, tx, streamType, streamID, nil, nil)
	if err != nil {
		return nil, 0, err
	}
	decoded, err := deps.Codec.Decode(ctx, tx, st.Events)
	if err != nil {
		return nil, 0, err
	}
	return decoded, st.Version(), nil
}

func appendAndProject(ctx context.Context, tx pgx.Tx, deps CommandDeps, streamType, streamID string, expectedVersion int64, domainEvents []any) ([]store.PersistedEvent, error) {
	if len(domainEvents) == 0 {
		return nil, nil
	}
	encoded, err := deps.Codec.Encode(ctx, tx, streamType, streamID, domainEvents)
	if err != nil {
		return nil, err
	}
	exp := store.NoStream()
	if expectedVersion > 0 {
		exp = store.Exact(expectedVersion)
	}
	res, err := deps.Store.Append(ctx, tx, exp, encoded)
	if err != nil {
		return nil, err
	}
	for _, pe := range res.Events {
		if deps.PatientsProj != nil {
			if err := deps.PatientsProj.Handle(ctx, tx, pe); err != nil {
				return nil, err
			}
		}
		if deps.QueueProj != nil {
			if err := deps.QueueProj.Handle(ctx, tx, pe); err != nil {
				return nil, err
			}
		}
		if deps.CredentialsProj != nil {
			if err := deps.CredentialsProj.Handle(ctx, tx, pe); err != nil {
				return nil, err
			}
		}
	}
	return res.Events, nil
}

// RegisterCommandHandlers registers all reception command handlers on bus.
func RegisterCommandHandlers(bus *command.Bus, deps CommandDeps) error {
	if err := command.Register(bus, cmdFn[*commandsv1.RegisterPatient](func(ctx context.Context, cmd *commandsv1.RegisterPatient) error {
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil || pid == uuid.Nil() {
			return domain.ErrInvalidPatientDetails
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			canonicalEmail := domain.CanonicalizeEmail(cmd.GetEmail())
			if bidx := deps.Crypto.BlindIndex(canonicalEmail); bidx != nil {
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reception.patients WHERE email_bidx = $1)`, *bidx).Scan(&exists); err != nil {
					return err
				}
				if exists {
					return domain.ErrEmailAlreadyRegistered
				}
			}

			state, ver, err := loadPatient(ctx, tx, deps, pid.String())
			if err != nil {
				return err
			}
			dcmd := domain.RegisterPatientCmd{
				PatientID:    pid,
				FullName:     cmd.GetFullName(),
				Email:        cmd.GetEmail(),
				Phone:        cmd.GetPhone(),
				DateOfBirth:  cmd.GetDateOfBirth(),
				RegisteredAt: tsOrNow(cmd.GetRegisteredAt()),
			}
			evs, err := domain.DecideRegisterPatient(state, dcmd)
			if err != nil || len(evs) == 0 {
				return err
			}
			if _, err := deps.Crypto.KeyStore.CreateKey(ctx, tx, persistence.DEKScopePatient, pid.String()); err != nil {
				if errors.Is(err, encryption.ErrKeyDestroyed) {
					return domain.ErrPatientDataErased
				}
				return err
			}
			if _, err := appendAndProject(ctx, tx, deps, persistence.StreamTypePatient, pid.String(), ver, evs); err != nil {
				if isUniqueViolation(err) {
					return domain.ErrEmailAlreadyRegistered
				}
				return err
			}
			return nil
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.IssueKioskCredential](func(ctx context.Context, cmd *commandsv1.IssueKioskCredential) error {
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil {
			return domain.ErrInvalidPatientDetails
		}
		cid, err := uuid.Parse(cmd.GetCredentialId())
		if err != nil {
			return domain.ErrInvalidPatientDetails
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var erased bool
			err := tx.QueryRow(ctx, `SELECT erased FROM reception.patients WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrPatientNotFound
			}
			if err != nil {
				return err
			}
			if erased {
				return domain.ErrPatientDataErased
			}
			state, ver, err := loadPatient(ctx, tx, deps, pid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideIssueKioskCredential(state, domain.IssueKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    cmd.GetTokenHash(),
				IssuedAt:     tsOrNow(cmd.GetIssuedAt()),
				ExpiresAt:    tsOrNow(cmd.GetExpiresAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypePatient, pid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.VerifyKioskCredential](func(ctx context.Context, cmd *commandsv1.VerifyKioskCredential) error {
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil {
			return domain.ErrInvalidCredential
		}
		cid, err := uuid.Parse(cmd.GetCredentialId())
		if err != nil {
			return domain.ErrInvalidCredential
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var erased bool
			err := tx.QueryRow(ctx, `SELECT erased FROM reception.patients WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrInvalidCredential
			}
			if err != nil {
				return err
			}
			if erased {
				return domain.ErrPatientDataErased
			}
			state, ver, err := loadPatient(ctx, tx, deps, pid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideVerifyKioskCredential(state, domain.VerifyKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				TokenHash:    cmd.GetTokenHash(),
				VerifiedAt:   tsOrNow(cmd.GetVerifiedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypePatient, pid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.RevokeKioskCredential](func(ctx context.Context, cmd *commandsv1.RevokeKioskCredential) error {
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil {
			return domain.ErrInvalidPatientDetails
		}
		cid, err := uuid.Parse(cmd.GetCredentialId())
		if err != nil {
			return domain.ErrCredentialNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadPatient(ctx, tx, deps, pid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideRevokeKioskCredential(state, domain.RevokeKioskCredentialCmd{
				PatientID:    pid,
				CredentialID: cid,
				RevokedAt:    tsOrNow(cmd.GetRevokedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypePatient, pid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.ErasePatientData](func(ctx context.Context, cmd *commandsv1.ErasePatientData) error {
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil {
			return domain.ErrPatientNotFound
		}
		var erasedCommitted bool
		err = cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var erased bool
			err := tx.QueryRow(ctx, `SELECT erased FROM reception.patients WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrPatientNotFound
			}
			if err != nil {
				return err
			}
			state, ver, err := loadPatient(ctx, tx, deps, pid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideErasePatientData(state, domain.ErasePatientDataCmd{
				PatientID: pid,
				Reason:    cmd.GetReason(),
				ErasedAt:  tsOrNow(cmd.GetErasedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			persisted, err := appendAndProject(ctx, tx, deps, persistence.StreamTypePatient, pid.String(), ver, evs)
			if err != nil {
				return err
			}
			if err := deps.Crypto.KeyStore.DestroyKeys(ctx, tx, persistence.DEKScopePatient, pid.String()); err != nil {
				return err
			}
			if deps.SnapshotStore != nil {
				if err := deps.SnapshotStore.Delete(ctx, tx, persistence.StreamTypePatient, pid.String()); err != nil {
					return err
				}
				rows, err := tx.Query(ctx, `SELECT entry_id::text FROM reception.queue_entries WHERE patient_id = $1`, pid)
				if err != nil {
					return err
				}
				var eids []string
				for rows.Next() {
					var eid string
					if err := rows.Scan(&eid); err != nil {
						rows.Close()
						return err
					}
					eids = append(eids, eid)
				}
				rows.Close()
				for _, eid := range eids {
					if err := deps.SnapshotStore.Delete(ctx, tx, persistence.StreamTypeQueueEntry, eid); err != nil {
						return err
					}
				}
			}
			ev := evs[0].(eventsv1.PatientErased)
			if deps.Outbox != nil {
				if err := deps.Outbox.PublishPatientErased(ctx, tx, &pubeventsv1.PatientErased{
					EventId:   persisted[0].EventID.String(),
					PatientId: ev.PatientID.String(),
					Reason:    ev.Reason,
					ErasedAt:  timestamppb.New(ev.ErasedAt),
				}); err != nil {
					return err
				}
			}
			erasedCommitted = true
			return nil
		})
		if err != nil {
			return err
		}
		if erasedCommitted && deps.CachingKeyring != nil {
			deps.CachingKeyring.Invalidate()
		}
		return nil
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.CheckInPatient](func(ctx context.Context, cmd *commandsv1.CheckInPatient) error {
		eid, err := uuid.Parse(cmd.GetEntryId())
		if err != nil || eid == uuid.Nil() {
			return domain.ErrInvalidQueueInput
		}
		pid, err := uuid.Parse(cmd.GetPatientId())
		if err != nil || pid == uuid.Nil() {
			return domain.ErrInvalidQueueInput
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var erased bool
			err := tx.QueryRow(ctx, `SELECT erased FROM reception.patients WHERE patient_id = $1 FOR UPDATE`, pid).Scan(&erased)
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrPatientNotFound
			}
			if err != nil {
				return err
			}
			if erased {
				return domain.ErrPatientDataErased
			}
			destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.DEKScopePatient, pid.String())
			if err != nil {
				return err
			}
			if destroyed {
				return domain.ErrPatientDataErased
			}
			var hasActive bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reception.queue_entries WHERE patient_id = $1 AND status IN ('waiting', 'called'))`, pid).Scan(&hasActive); err != nil {
				return err
			}
			if hasActive {
				return domain.ErrActiveQueueEntryExists
			}
			ticket := cmd.GetTicketNumber()
			if ticket <= 0 {
				if err := tx.QueryRow(ctx, `SELECT nextval('reception.queue_ticket_seq')`).Scan(&ticket); err != nil {
					return err
				}
			}
			state, ver, err := loadQueueEntry(ctx, tx, deps, eid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideCheckInPatient(state, domain.CheckInPatientCmd{
				EntryID:        eid,
				PatientID:      pid,
				TicketNumber:   ticket,
				ReasonForVisit: cmd.GetReasonForVisit(),
				CheckedInAt:    tsOrNow(cmd.GetCheckedInAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypeQueueEntry, eid.String(), ver, evs)
			if isUniqueViolation(err) {
				return domain.ErrActiveQueueEntryExists
			}
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.CallNextPatient](func(ctx context.Context, cmd *commandsv1.CallNextPatient) error {
		eid, err := uuid.Parse(cmd.GetEntryId())
		if err != nil || eid == uuid.Nil() {
			return domain.ErrQueueEntryNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadQueueEntry(ctx, tx, deps, eid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideCallNextPatient(state, domain.CallNextPatientCmd{
				EntryID:  eid,
				Room:     cmd.GetRoom(),
				CalledAt: tsOrNow(cmd.GetCalledAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			persisted, err := appendAndProject(ctx, tx, deps, persistence.StreamTypeQueueEntry, eid.String(), ver, evs)
			if err != nil {
				return err
			}
			ev := evs[0].(eventsv1.PatientCalled)
			if deps.Outbox != nil {
				if err := deps.Outbox.PublishPatientCalled(ctx, tx, &pubeventsv1.PatientCalled{
					EventId:   persisted[0].EventID.String(),
					EntryId:   ev.EntryID.String(),
					PatientId: ev.PatientID.String(),
					Room:      ev.Room,
					CalledAt:  timestamppb.New(ev.CalledAt),
				}); err != nil {
					return err
				}
			}
			return nil
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.CancelQueueEntry](func(ctx context.Context, cmd *commandsv1.CancelQueueEntry) error {
		eid, err := uuid.Parse(cmd.GetEntryId())
		if err != nil {
			return domain.ErrQueueEntryNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadQueueEntry(ctx, tx, deps, eid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideCancelQueueEntry(state, domain.CancelQueueEntryCmd{
				EntryID:     eid,
				Reason:      cmd.GetReason(),
				CancelledAt: tsOrNow(cmd.GetCancelledAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypeQueueEntry, eid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.MarkNoShow](func(ctx context.Context, cmd *commandsv1.MarkNoShow) error {
		eid, err := uuid.Parse(cmd.GetEntryId())
		if err != nil {
			return domain.ErrQueueEntryNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadQueueEntry(ctx, tx, deps, eid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideMarkNoShow(state, domain.MarkNoShowCmd{
				EntryID:  eid,
				MarkedAt: tsOrNow(cmd.GetMarkedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypeQueueEntry, eid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[domain.CompleteQueueEntryCmd](func(ctx context.Context, cmd domain.CompleteQueueEntryCmd) error {
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadQueueEntry(ctx, tx, deps, cmd.EntryID.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideCompleteQueueEntry(state, cmd)
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, persistence.StreamTypeQueueEntry, cmd.EntryID.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	return nil
}
