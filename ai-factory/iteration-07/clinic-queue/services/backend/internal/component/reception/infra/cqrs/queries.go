package cqrs

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

// QueryHandlers serves reception read models.
type QueryHandlers struct {
	db cqrspostgres.DBTX
}

func NewQueryHandlers(db cqrspostgres.DBTX) *QueryHandlers {
	return &QueryHandlers{db: db}
}

func RegisterQueryHandlers(bus *query.Bus, handlers *QueryHandlers) error {
	if err := query.Register[*public.GetPatientRequest, *public.GetPatientResponse](bus, query.Func[*public.GetPatientRequest, *public.GetPatientResponse](handlers.handleGetPatient)); err != nil {
		return err
	}
	return query.Register[*public.ListQueueEntriesRequest, *public.ListQueueEntriesResponse](bus, query.Func[*public.ListQueueEntriesRequest, *public.ListQueueEntriesResponse](handlers.handleListQueueEntries))
}

func (h *QueryHandlers) handleGetPatient(ctx context.Context, req *public.GetPatientRequest) (*public.GetPatientResponse, error) {
	patientID := strings.TrimSpace(req.GetPatientId())
	if patientID == "" {
		return nil, public.ErrInvalidRequest
	}
	var (
		fullName     string
		contactPhone string
		erased       bool
		registeredAt string
		updatedAt    string
		erasedAt     string
	)
	err := h.db.QueryRow(ctx, `
		SELECT full_name, contact_phone, erased, registered_at, updated_at, erased_at
		FROM reception.patient_directory
		WHERE patient_id = $1`, patientID).Scan(&fullName, &contactPhone, &erased, &registeredAt, &updatedAt, &erasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrPatientNotFound
	}
	if err != nil {
		return nil, err
	}
	if erased {
		fullName = ""
		contactPhone = ""
	}
	return &public.GetPatientResponse{
		PatientId:    patientID,
		FullName:     fullName,
		ContactPhone: contactPhone,
		Erased:       erased,
		RegisteredAt: public.StringToTimestamp(registeredAt),
		UpdatedAt:    public.StringToTimestamp(updatedAt),
		ErasedAt:     public.StringToTimestamp(erasedAt),
	}, nil
}

func (h *QueryHandlers) handleListQueueEntries(ctx context.Context, req *public.ListQueueEntriesRequest) (*public.ListQueueEntriesResponse, error) {
	patientID := strings.TrimSpace(req.GetPatientId())
	var (
		rows pgx.Rows
		err  error
	)
	if patientID == "" {
		rows, err = h.db.Query(ctx, `
			SELECT entry_id, patient_id, priority, status, room, reason_code,
			       checked_in_at, called_at, cancelled_at, marked_at
			FROM reception.queue_board
			ORDER BY checked_in_at, entry_id`)
	} else {
		rows, err = h.db.Query(ctx, `
			SELECT entry_id, patient_id, priority, status, room, reason_code,
			       checked_in_at, called_at, cancelled_at, marked_at
			FROM reception.queue_board
			WHERE patient_id = $1
			ORDER BY checked_in_at, entry_id`, patientID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]*public.QueueEntrySummary, 0)
	for rows.Next() {
		var (
			entryID     string
			pid         string
			priority    string
			status      string
			room        string
			reasonCode  string
			checkedInAt string
			calledAt    string
			cancelledAt string
			markedAt    string
		)
		if scanErr := rows.Scan(&entryID, &pid, &priority, &status, &room, &reasonCode, &checkedInAt, &calledAt, &cancelledAt, &markedAt); scanErr != nil {
			return nil, scanErr
		}
		entries = append(entries, &public.QueueEntrySummary{
			EntryId:     entryID,
			PatientId:   pid,
			Priority:    priority,
			Status:      status,
			Room:        room,
			ReasonCode:  reasonCode,
			CheckedInAt: public.StringToTimestamp(checkedInAt),
			CalledAt:    public.StringToTimestamp(calledAt),
			CancelledAt: public.StringToTimestamp(cancelledAt),
			MarkedAt:    public.StringToTimestamp(markedAt),
		})
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, rowsErr
	}
	return &public.ListQueueEntriesResponse{Entries: entries}, nil
}
