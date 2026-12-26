package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	localpersist "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	qryv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
)

// Handlers wires consultations command and query handlers.
type Handlers struct {
	pool              *pgxpool.Pool
	ticketAdapter     persistence.Adapter[domain.TicketEligibility, any]
	consultationRepo  *cqrspostgres.EventRepository[any]
	consultationAdapt persistence.Adapter[domain.Consultation, any]
	keyStore          *encryptionpg.Store
	codec             *localpersist.EventCodec
}

// NewHandlers constructs consultations Handlers.
func NewHandlers(
	pool *pgxpool.Pool,
	ticketAdapter persistence.Adapter[domain.TicketEligibility, any],
	consultationRepo *cqrspostgres.EventRepository[any],
	consultationAdapt persistence.Adapter[domain.Consultation, any],
	keyStore *encryptionpg.Store,
	codec *localpersist.EventCodec,
) *Handlers {
	return &Handlers{
		pool:              pool,
		ticketAdapter:     ticketAdapter,
		consultationRepo:  consultationRepo,
		consultationAdapt: consultationAdapt,
		keyStore:          keyStore,
		codec:             codec,
	}
}

// HandleRecordCalledTicket records ticket eligibility (internal policy command).
func (h *Handlers) HandleRecordCalledTicket(ctx context.Context, cmd domain.RecordCalledTicket) error {
	handler, err := persistence.NewCommandHandler(
		h.ticketAdapter,
		func(c domain.RecordCalledTicket) string { return c.TicketID.String() },
		domain.DecideRecordCalledTicket,
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleStartConsultation checks called_tickets and IsDestroyed inside the write tx before starting.
func (h *Handlers) HandleStartConsultation(ctx context.Context, cmd *cmdv1.StartConsultation) error {
	cid, err := uuid.Parse(cmd.GetConsultationId())
	if err != nil || cid == uuid.Nil() {
		return domain.ErrInvalidConsultationDetails
	}
	tid, err := uuid.Parse(cmd.GetTicketId())
	if err != nil || tid == uuid.Nil() {
		return domain.ErrInvalidConsultationDetails
	}
	pid, err := uuid.Parse(cmd.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return domain.ErrInvalidConsultationDetails
	}
	clinID, err := uuid.Parse(cmd.GetClinicianId())
	if err != nil || clinID == uuid.Nil() {
		return domain.ErrInvalidConsultationDetails
	}
	startedAt := tsOrNow(cmd.GetStartedAt())

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var ticketPatientID string
		ticketCalled := true
		qErr := tx.QueryRow(ctx, `SELECT patient_id FROM consultations.called_tickets WHERE ticket_id = $1`, tid.String()).Scan(&ticketPatientID)
		if errors.Is(qErr, pgx.ErrNoRows) {
			ticketCalled = false
		} else if qErr != nil {
			return fmt.Errorf("check called_tickets: %w", qErr)
		}

		var existingCID string
		ticketStarted := true
		qErr = tx.QueryRow(ctx, `SELECT consultation_id FROM consultations.consultation_summaries WHERE ticket_id = $1`, tid.String()).Scan(&existingCID)
		if errors.Is(qErr, pgx.ErrNoRows) {
			ticketStarted = false
		} else if qErr != nil {
			return fmt.Errorf("check existing consultation for ticket: %w", qErr)
		}

		destroyed, err := h.keyStore.IsDestroyed(ctx, tx, localpersist.PatientPIIScope, pid.String())
		if err != nil {
			return fmt.Errorf("check patient key destroyed: %w", err)
		}

		streamID := cid.String()
		events, ver, err := h.consultationRepo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load consultation stream: %w", err)
		}
		state := domain.InitialConsultation(streamID)
		for _, ev := range events {
			state = domain.EvolveConsultation(state, ev)
		}
		newEvents, err := domain.DecideStartConsultation(state, domain.StartConsultation{
			ConsultationID: cid,
			TicketID:       tid,
			PatientID:      pid,
			ClinicianID:    clinID,
			StartedAt:      startedAt,
			TicketCalled:   ticketCalled && ticketPatientID == pid.String(),
			TicketStarted:  ticketStarted,
			PatientErased:  destroyed,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		if err := h.consultationRepo.AppendTx(ctx, tx, streamID, ver, newEvents); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.ErrConsultationAlreadyStarted
			}
			return err
		}
		return nil
	})
}

// HandleRecordNotes checks IsDestroyed inside the write tx so erased patients cannot receive new PII writes.
func (h *Handlers) HandleRecordNotes(ctx context.Context, cmd *cmdv1.RecordConsultationNotes) error {
	cid, err := uuid.Parse(cmd.GetConsultationId())
	if err != nil || cid == uuid.Nil() {
		return domain.ErrConsultationNotFound
	}
	recordedAt := tsOrNow(cmd.GetRecordedAt())

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := cid.String()
		events, ver, err := h.consultationRepo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load consultation stream: %w", err)
		}
		state := domain.InitialConsultation(streamID)
		for _, ev := range events {
			state = domain.EvolveConsultation(state, ev)
		}
		destroyed := false
		if state.Exists {
			destroyed, err = h.keyStore.IsDestroyed(ctx, tx, localpersist.PatientPIIScope, state.PatientID.String())
			if err != nil {
				return fmt.Errorf("check patient key destroyed: %w", err)
			}
		}
		newEvents, err := domain.DecideRecordConsultationNotes(state, domain.RecordConsultationNotes{
			ConsultationID: cid,
			Notes:          cmd.GetNotes(),
			RecordedAt:     recordedAt,
			PatientErased:  destroyed,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		if err := h.consultationRepo.AppendTx(ctx, tx, streamID, ver, newEvents); err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatientErased
			}
			return err
		}
		return nil
	})
}

// HandleRecordOutcome checks IsDestroyed inside the write tx before encrypting the outcome summary.
func (h *Handlers) HandleRecordOutcome(ctx context.Context, cmd *cmdv1.RecordConsultationOutcome) error {
	cid, err := uuid.Parse(cmd.GetConsultationId())
	if err != nil || cid == uuid.Nil() {
		return domain.ErrConsultationNotFound
	}
	recordedAt := tsOrNow(cmd.GetRecordedAt())

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := cid.String()
		events, ver, err := h.consultationRepo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load consultation stream: %w", err)
		}
		state := domain.InitialConsultation(streamID)
		for _, ev := range events {
			state = domain.EvolveConsultation(state, ev)
		}
		destroyed := false
		if state.Exists {
			destroyed, err = h.keyStore.IsDestroyed(ctx, tx, localpersist.PatientPIIScope, state.PatientID.String())
			if err != nil {
				return fmt.Errorf("check patient key destroyed: %w", err)
			}
		}
		newEvents, err := domain.DecideRecordConsultationOutcome(state, domain.RecordConsultationOutcome{
			ConsultationID: cid,
			OutcomeCode:    cmd.GetOutcomeCode(),
			Summary:        cmd.GetSummary(),
			RecordedAt:     recordedAt,
			PatientErased:  destroyed,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		if err := h.consultationRepo.AppendTx(ctx, tx, streamID, ver, newEvents); err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatientErased
			}
			return err
		}
		return nil
	})
}

// HandleCompleteConsultation transitions an active consultation with an outcome to completed.
func (h *Handlers) HandleCompleteConsultation(ctx context.Context, cmd *cmdv1.CompleteConsultation) error {
	cid, err := uuid.Parse(cmd.GetConsultationId())
	if err != nil || cid == uuid.Nil() {
		return domain.ErrConsultationNotFound
	}
	handler, err := persistence.NewCommandHandler(
		h.consultationAdapt,
		func(c *cmdv1.CompleteConsultation) string { return c.GetConsultationId() },
		func(state domain.Consultation, c *cmdv1.CompleteConsultation) ([]any, error) {
			return domain.DecideCompleteConsultation(state, domain.CompleteConsultation{
				ConsultationID: cid,
				CompletedAt:    tsOrNow(c.GetCompletedAt()),
			})
		},
	)
	if err != nil {
		return err
	}
	return handler.Handle(ctx, cmd)
}

// HandleEraseConsultationPatientData uses explicit InTx (not SnapshotAdapter) so the deleted
// snapshot is never re-written after erasure.
func (h *Handlers) HandleEraseConsultationPatientData(ctx context.Context, cmd domain.EraseConsultationPatientData) error {
	if cmd.ConsultationID == uuid.Nil() {
		return domain.ErrConsultationNotFound
	}
	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := cmd.ConsultationID.String()
		events, ver, err := h.consultationRepo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load consultation stream: %w", err)
		}
		state := domain.InitialConsultation(streamID)
		for _, ev := range events {
			state = domain.EvolveConsultation(state, ev)
		}
		newEvents, err := domain.DecideEraseConsultationPatientData(state, cmd)
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		return h.consultationRepo.AppendTx(ctx, tx, streamID, ver, newEvents)
	})
}

// HandleGetConsultation reads a single consultation summary inside an explicit read-only tx.
func (h *Handlers) HandleGetConsultation(ctx context.Context, q *qryv1.GetConsultation) (*qryv1.ConsultationView, error) {
	cid, err := uuid.Parse(q.GetConsultationId())
	if err != nil || cid == uuid.Nil() {
		return nil, public.ErrNotFound
	}
	var view *qryv1.ConsultationView
	err = cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		sessions := localpersist.NewSessionCache(h.codec.KeyStore(), h.codec.Envelope())
		defer sessions.Close()
		dep := localpersist.FieldDep{DB: tx, Sessions: sessions}

		res, err := scanConsultationRow(ctx, dep, tx.QueryRow(ctx, `
			SELECT consultation_id, ticket_id, patient_id, clinician_id, status,
			       notes_ct, outcome_code, summary_ct, patient_erased,
			       started_at, completed_at, erased_at
			FROM consultations.consultation_summaries
			WHERE consultation_id = $1
		`, cid.String()))
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if err != nil {
			return err
		}
		view = res
		return nil
	})
	return view, err
}

// HandleListConsultationsByPatient lists consultations for a patient using a single SessionCache.
func (h *Handlers) HandleListConsultationsByPatient(ctx context.Context, q *qryv1.ListConsultationsByPatient) (*qryv1.ConsultationListView, error) {
	pid, err := uuid.Parse(q.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return &qryv1.ConsultationListView{Consultations: []*qryv1.ConsultationView{}}, nil
	}
	list := &qryv1.ConsultationListView{Consultations: []*qryv1.ConsultationView{}}
	err = cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT consultation_id, ticket_id, patient_id, clinician_id, status,
			       notes_ct, outcome_code, summary_ct, patient_erased,
			       started_at, completed_at, erased_at
			FROM consultations.consultation_summaries
			WHERE patient_id = $1
			ORDER BY started_at ASC
		`, pid.String())
		if err != nil {
			return fmt.Errorf("query consultation_summaries: %w", err)
		}
		defer rows.Close()

		sessions := localpersist.NewSessionCache(h.codec.KeyStore(), h.codec.Envelope())
		defer sessions.Close()
		dep := localpersist.FieldDep{DB: tx, Sessions: sessions}

		for rows.Next() {
			v, err := scanConsultationRow(ctx, dep, rows)
			if err != nil {
				return err
			}
			list.Consultations = append(list.Consultations, v)
		}
		return rows.Err()
	})
	return list, err
}

// ListConsultationIDsByPatient returns consultation IDs belonging to patientID (used by PatientErasurePolicy).
func ListConsultationIDsByPatient(ctx context.Context, pool *pgxpool.Pool, patientID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := cqrspostgres.InReadTx(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT consultation_id FROM consultations.consultation_summaries
			WHERE patient_id = $1
		`, patientID.String())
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

func scanConsultationRow(ctx context.Context, dep localpersist.FieldDep, row pgx.Row) (*qryv1.ConsultationView, error) {
	var (
		cid           string
		tid           string
		pid           string
		clinID        string
		status        string
		notesCT       []byte
		outcomeCode   string
		summaryCT     []byte
		patientErased bool
		startedAt     time.Time
		completedAt   *time.Time
		erasedAt      *time.Time
	)
	if err := row.Scan(&cid, &tid, &pid, &clinID, &status, &notesCT, &outcomeCode, &summaryCT, &patientErased, &startedAt, &completedAt, &erasedAt); err != nil {
		return nil, err
	}
	res := &qryv1.ConsultationView{
		ConsultationId: cid,
		TicketId:       tid,
		PatientId:      pid,
		ClinicianId:    clinID,
		Status:         status,
		OutcomeCode:    outcomeCode,
		PatientErased:  patientErased,
		StartedAt:      timestamppb.New(startedAt.UTC()),
	}
	if completedAt != nil {
		res.CompletedAt = timestamppb.New(completedAt.UTC())
	}
	if erasedAt != nil {
		res.ErasedAt = timestamppb.New(erasedAt.UTC())
	}
	if !patientErased {
		if len(notesCT) > 0 {
			notes, err := localpersist.DecryptRawString(ctx, dep, pid, notesCT, []byte("consultations:summary:"+cid+":notes"))
			if err != nil {
				return nil, err
			}
			res.Notes = notes
		}
		if len(summaryCT) > 0 {
			summary, err := localpersist.DecryptRawString(ctx, dep, pid, summaryCT, []byte("consultations:summary:"+cid+":summary"))
			if err != nil {
				return nil, err
			}
			res.Summary = summary
		}
	}
	return res, nil
}

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}
