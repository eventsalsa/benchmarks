package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/projections"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	pubeventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/events/v1"
)

type cmdFn[C any] func(ctx context.Context, cmd C) error

func (f cmdFn[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

// OutboxPublisher writes consultations integration contracts atomically within the command transaction.
type OutboxPublisher interface {
	PublishConsultationCompleted(ctx context.Context, tx pgx.Tx, ev *pubeventsv1.ConsultationCompleted) error
}

// CommandDeps groups dependencies for consultations command handlers.
type CommandDeps struct {
	Pool          *pgxpool.Pool
	Store         *storepostgres.Store
	SnapshotStore *snapshotpostgres.Store
	Codec         *persistence.EventCodec
	Crypto        *persistence.Crypto
	SummaryProj   *projections.ConsultationsSummaryProjection
	IndexProj     *projections.PatientConsultationIndexProjection
	Outbox        OutboxPublisher
}

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}

func loadConsultation(ctx context.Context, tx pgx.Tx, deps CommandDeps, cid string) (domain.ConsultationState, int64, error) {
	st, err := deps.Store.ReadStream(ctx, tx, persistence.StreamTypeConsultation, cid, nil, nil)
	if err != nil {
		return domain.ConsultationState{}, 0, err
	}
	decoded, err := deps.Codec.Decode(ctx, tx, st.Events)
	if err != nil {
		return domain.ConsultationState{}, 0, err
	}
	s := domain.InitialConsultation(cid)
	for _, ev := range decoded {
		s = domain.EvolveConsultation(s, ev)
	}
	return s, st.Version(), nil
}

func appendAndProject(ctx context.Context, tx pgx.Tx, deps CommandDeps, cid string, expectedVersion int64, domainEvents []any) ([]store.PersistedEvent, error) {
	if len(domainEvents) == 0 {
		return nil, nil
	}
	encoded, err := deps.Codec.Encode(ctx, tx, persistence.StreamTypeConsultation, cid, domainEvents)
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
		if deps.SummaryProj != nil {
			if err := deps.SummaryProj.Handle(ctx, tx, pe); err != nil {
				return nil, err
			}
		}
		if deps.IndexProj != nil {
			if err := deps.IndexProj.Handle(ctx, tx, pe); err != nil {
				return nil, err
			}
		}
	}
	return res.Events, nil
}

// RegisterCommandHandlers registers all consultations command handlers on bus.
func RegisterCommandHandlers(bus *command.Bus, deps CommandDeps) error {
	if err := command.Register(bus, cmdFn[domain.PrepareConsultationCmd](func(ctx context.Context, cmd domain.PrepareConsultationCmd) error {
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			var existing bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM consultations.consultations_summary WHERE entry_id = $1)`, cmd.EntryID).Scan(&existing); err != nil {
				return err
			}
			if existing {
				return nil
			}
			state, ver, err := loadConsultation(ctx, tx, deps, cmd.ConsultationID.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecidePrepareConsultation(state, cmd)
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, cmd.ConsultationID.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.StartConsultation](func(ctx context.Context, cmd *commandsv1.StartConsultation) error {
		cid, err := uuid.Parse(cmd.GetConsultationId())
		if err != nil {
			return domain.ErrConsultationNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadConsultation(ctx, tx, deps, cid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideStartConsultation(state, domain.StartConsultationCmd{
				ConsultationID: cid,
				ClinicianID:    cmd.GetClinicianId(),
				StartedAt:      tsOrNow(cmd.GetStartedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, cid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.RecordConsultationNotes](func(ctx context.Context, cmd *commandsv1.RecordConsultationNotes) error {
		cid, err := uuid.Parse(cmd.GetConsultationId())
		if err != nil {
			return domain.ErrConsultationNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadConsultation(ctx, tx, deps, cid.String())
			if err != nil {
				return err
			}
			if state.Status == domain.ConsultationStatusNone {
				return domain.ErrConsultationNotFound
			}
			destroyed, err := deps.Crypto.KeyStore.IsDestroyed(ctx, tx, persistence.DEKScopePatient, state.PatientID.String())
			if err != nil {
				return err
			}
			if destroyed {
				return domain.ErrPatientDataErased
			}
			evs, err := domain.DecideRecordConsultationNotes(state, domain.RecordConsultationNotesCmd{
				ConsultationID: cid,
				Notes:          cmd.GetNotes(),
				Outcome:        cmd.GetOutcome(),
				RecordedAt:     tsOrNow(cmd.GetRecordedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			_, err = appendAndProject(ctx, tx, deps, cid.String(), ver, evs)
			return err
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[*commandsv1.CompleteConsultation](func(ctx context.Context, cmd *commandsv1.CompleteConsultation) error {
		cid, err := uuid.Parse(cmd.GetConsultationId())
		if err != nil {
			return domain.ErrConsultationNotFound
		}
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadConsultation(ctx, tx, deps, cid.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideCompleteConsultation(state, domain.CompleteConsultationCmd{
				ConsultationID: cid,
				Outcome:        cmd.GetOutcome(),
				CompletedAt:    tsOrNow(cmd.GetCompletedAt()),
			})
			if err != nil || len(evs) == 0 {
				return err
			}
			persisted, err := appendAndProject(ctx, tx, deps, cid.String(), ver, evs)
			if err != nil {
				return err
			}
			ev := evs[0].(eventsv1.ConsultationCompleted)
			if deps.Outbox != nil {
				if err := deps.Outbox.PublishConsultationCompleted(ctx, tx, &pubeventsv1.ConsultationCompleted{
					EventId:        persisted[0].EventID.String(),
					ConsultationId: ev.ConsultationID.String(),
					EntryId:        ev.EntryID.String(),
					PatientId:      ev.PatientID.String(),
					Outcome:        ev.Outcome,
					CompletedAt:    timestamppb.New(ev.CompletedAt),
				}); err != nil {
					return err
				}
			}
			return nil
		})
	})); err != nil {
		return err
	}

	if err := command.Register(bus, cmdFn[domain.EraseConsultationPatientDataCmd](func(ctx context.Context, cmd domain.EraseConsultationPatientDataCmd) error {
		return cqrspostgres.InTx(ctx, deps.Pool, func(ctx context.Context, tx pgx.Tx) error {
			state, ver, err := loadConsultation(ctx, tx, deps, cmd.ConsultationID.String())
			if err != nil {
				return err
			}
			evs, err := domain.DecideEraseConsultationPatientData(state, cmd)
			if err != nil || len(evs) == 0 {
				return err
			}
			if _, err := appendAndProject(ctx, tx, deps, cmd.ConsultationID.String(), ver, evs); err != nil {
				return err
			}
			if deps.SnapshotStore != nil {
				if err := deps.SnapshotStore.Delete(ctx, tx, persistence.StreamTypeConsultation, cmd.ConsultationID.String()); err != nil {
					return err
				}
			}
			return nil
		})
	})); err != nil {
		return err
	}

	return nil
}
