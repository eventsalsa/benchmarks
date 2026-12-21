package cqrs

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

// QueryHandlers serves consultation summaries and decrypts rotatable billing references.
type QueryHandlers struct {
	db       cqrspostgres.TxBeginner
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

func NewQueryHandlers(
	db cqrspostgres.TxBeginner,
	keyStore *encryptionpostgres.Store,
	env *envelope.Envelope,
) *QueryHandlers {
	return &QueryHandlers{db: db, keyStore: keyStore, env: env}
}

func RegisterQueryHandlers(bus *query.Bus, handlers *QueryHandlers) error {
	if err := query.Register[*public.GetConsultationRequest, *public.GetConsultationResponse](bus, query.Func[*public.GetConsultationRequest, *public.GetConsultationResponse](handlers.handleGetConsultation)); err != nil {
		return err
	}
	if err := query.Register[*public.ListConsultationsRequest, *public.ListConsultationsResponse](bus, query.Func[*public.ListConsultationsRequest, *public.ListConsultationsResponse](handlers.handleListConsultations)); err != nil {
		return err
	}
	return query.Register[*public.GetFollowUp, *public.FollowUpView](bus, query.Func[*public.GetFollowUp, *public.FollowUpView](handlers.handleGetFollowUp))
}

func (h *QueryHandlers) handleGetConsultation(ctx context.Context, req *public.GetConsultationRequest) (*public.GetConsultationResponse, error) {
	consultationID := strings.TrimSpace(req.GetConsultationId())
	if consultationID == "" {
		return nil, public.ErrInvalidRequest
	}
	var response *public.GetConsultationResponse
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			entryID       string
			patientID     string
			room          string
			status        string
			clinicianID   string
			billingCipher string
			noteCount     int32
			redacted      bool
			openedAt      string
			startedAt     string
			completedAt   string
			erasedAt      string
		)
		scanErr := tx.QueryRow(txCtx, `
			SELECT entry_id, patient_id, room, status, clinician_id, billing_ref_ciphertext,
			       note_count, redacted, opened_at, started_at, completed_at, erased_at
			FROM consultation.consultation_summaries
			WHERE consultation_id = $1`, consultationID).Scan(
			&entryID, &patientID, &room, &status, &clinicianID, &billingCipher,
			&noteCount, &redacted, &openedAt, &startedAt, &completedAt, &erasedAt,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrConsultationNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		billingRef := ""
		if !redacted && billingCipher != "" {
			decrypted, decryptErr := persistence.DecryptBillingRef(txCtx, tx, h.keyStore, h.env, consultationID, []byte(billingCipher))
			if decryptErr != nil {
				if errors.Is(decryptErr, encryption.ErrKeyNotFound) {
					return errors.Join(public.ErrConsultationNotFound, decryptErr)
				}
				return decryptErr
			}
			billingRef = decrypted
		}
		response = &public.GetConsultationResponse{
			ConsultationId: consultationID,
			EntryId:        entryID,
			PatientId:      patientID,
			Room:           room,
			Status:         status,
			ClinicianId:    clinicianID,
			BillingRef:     billingRef,
			NoteCount:      noteCount,
			Redacted:       redacted,
			OpenedAt:       public.StringToTimestamp(openedAt),
			StartedAt:      public.StringToTimestamp(startedAt),
			CompletedAt:    public.StringToTimestamp(completedAt),
			ErasedAt:       public.StringToTimestamp(erasedAt),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return response, nil
}

func (h *QueryHandlers) handleListConsultations(ctx context.Context, req *public.ListConsultationsRequest) (*public.ListConsultationsResponse, error) {
	patientID := strings.TrimSpace(req.GetPatientId())
	var response *public.ListConsultationsResponse
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			rows pgx.Rows
			err  error
		)
		if patientID == "" {
			rows, err = tx.Query(txCtx, `
				SELECT consultation_id, entry_id, patient_id, room, status, redacted,
				       opened_at, completed_at, erased_at
				FROM consultation.consultation_summaries
				ORDER BY opened_at, consultation_id`)
		} else {
			rows, err = tx.Query(txCtx, `
				SELECT consultation_id, entry_id, patient_id, room, status, redacted,
				       opened_at, completed_at, erased_at
				FROM consultation.consultation_summaries
				WHERE patient_id = $1
				ORDER BY opened_at, consultation_id`, patientID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()

		summaries := make([]*public.ConsultationSummary, 0)
		for rows.Next() {
			var (
				consultationID string
				entryID        string
				pid            string
				room           string
				status         string
				redacted       bool
				openedAt       string
				completedAt    string
				erasedAt       string
			)
			if scanErr := rows.Scan(&consultationID, &entryID, &pid, &room, &status, &redacted, &openedAt, &completedAt, &erasedAt); scanErr != nil {
				return scanErr
			}
			summaries = append(summaries, &public.ConsultationSummary{
				ConsultationId: consultationID,
				EntryId:        entryID,
				PatientId:      pid,
				Room:           room,
				Status:         status,
				Redacted:       redacted,
				OpenedAt:       public.StringToTimestamp(openedAt),
				CompletedAt:    public.StringToTimestamp(completedAt),
				ErasedAt:       public.StringToTimestamp(erasedAt),
			})
		}
		if rowsErr := rows.Err(); rowsErr != nil {
			return rowsErr
		}
		response = &public.ListConsultationsResponse{Consultations: summaries}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return response, nil
}
