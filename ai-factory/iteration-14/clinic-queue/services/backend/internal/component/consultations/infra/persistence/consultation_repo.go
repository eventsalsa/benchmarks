package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	"github.com/example/clinic-queue/services/backend/internal/platform/crypto"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// ConsultationAdapterWrapper optionally decorates a Consultation persistence.Adapter.
type ConsultationAdapterWrapper func(persistence.Adapter[domain.Consultation, any]) persistence.Adapter[domain.Consultation, any]

// ConsultationStore executes state-based Consultation commands inside explicit transactions
// through real persistence.Adapter seams.
type ConsultationStore struct {
	rwDB        schemaiso.TxBeginner
	env         *envelope.Envelope
	keyStore    *encpostgres.Store
	outbox      OutboxWriter
	wrapAdapter ConsultationAdapterWrapper
}

// NewConsultationStore constructs a ConsultationStore.
func NewConsultationStore(
	rwDB schemaiso.TxBeginner,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	outbox OutboxWriter,
	wrappers ...ConsultationAdapterWrapper,
) *ConsultationStore {
	var wrap ConsultationAdapterWrapper
	if len(wrappers) > 0 {
		wrap = wrappers[0]
	}
	return &ConsultationStore{
		rwDB:        rwDB,
		env:         env,
		keyStore:    keyStore,
		outbox:      outbox,
		wrapAdapter: wrap,
	}
}

func (s *ConsultationStore) wrap(a persistence.Adapter[domain.Consultation, any]) persistence.Adapter[domain.Consultation, any] {
	if s.wrapAdapter != nil {
		return s.wrapAdapter(a)
	}
	return a
}

// Prepare creates a consultation keyed uniquely by queue_entry_id (idempotent on duplicates)
// routed through the store's persistence.Adapter seam.
//
// Dual-publish ordering note: when reception dual-publishes patient_called.v1 (nil triage_priority)
// and patient_called.v2 (populated triage_priority) for the same queue_entry_id, if v1 arrives first
// and inserts triage_priority = NULL, a subsequent v2 delivery safely backfills triage_priority ONLY
// where currently NULL (never overwriting an existing value, never duplicating consultations, and never
// resurrecting erased keys). All other duplicate deliveries are zero-write idempotent no-ops.
//
// Checks patient_privacy_records.erased AND IsDestroyed before calling CreateKey so delayed
// patient_called deliveries never resurrect erased keys.
func (s *ConsultationStore) Prepare(ctx context.Context, cmd domain.PrepareConsultation) error {
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.Consultation) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var (
				existingID       string
				existingPriority *string
			)
			err := tx.QueryRow(txCtx, `
				SELECT consultation_id, triage_priority
				FROM consultations.consultations
				WHERE queue_entry_id = $1
			`, cmd.QueueEntryID).Scan(&existingID, &existingPriority)
			if err == nil {
				// If legacy v1 arrived before v2, populate triage_priority strictly once when NULL.
				if existingPriority == nil && cmd.TriagePriority != nil {
					if prio := strings.TrimSpace(*cmd.TriagePriority); prio != "" {
						if _, uErr := tx.Exec(txCtx, `
							UPDATE consultations.consultations
							SET triage_priority = $2
							WHERE consultation_id = $1 AND triage_priority IS NULL
						`, existingID, prio); uErr != nil {
							return uErr
						}
					}
				}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			emitted, decErr := decide(domain.InitialConsultation(id))
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			ev := emitted[0].(eventsv2.ConsultationPrepared)

			// Serialize against concurrent erasure via INSERT ON CONFLICT DO NOTHING + FOR UPDATE.
			erased, err := isPatientErasedForUpdate(txCtx, tx, ev.PatientID)
			if err != nil {
				return err
			}
			destroyed, err := s.keyStore.IsDestroyed(txCtx, tx, PatientKeyScope, ev.PatientID)
			if err != nil {
				return fmt.Errorf("check key tombstone: %w", err)
			}

			_, err = tx.Exec(txCtx, `
				INSERT INTO consultations.consultations (
					consultation_id, queue_entry_id, patient_id, triage_priority, status, called_by, called_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, $7, 1)
			`, ev.ConsultationID, ev.QueueEntryID, ev.PatientID, ev.TriagePriority, string(domain.ConsultationStatusAwaitingStart), ev.CalledBy, ev.CalledAt.UTC())
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					// Duplicate queue_entry_id delivery under race -> ensure v2 triage_priority fills NULL if needed.
					if ev.TriagePriority != nil && *ev.TriagePriority != "" {
						if _, uErr := tx.Exec(txCtx, `
							UPDATE consultations.consultations
							SET triage_priority = $2
							WHERE queue_entry_id = $1 AND triage_priority IS NULL
						`, ev.QueueEntryID, *ev.TriagePriority); uErr != nil {
							return uErr
						}
					}
					return nil
				}
				return err
			}

			if erased || destroyed {
				return nil
			}

			// Create DEK only if active key does not already exist for this patient across visits.
			if _, err := s.keyStore.GetActiveKey(txCtx, tx, PatientKeyScope, ev.PatientID); errors.Is(err, encryption.ErrKeyNotFound) {
				if _, createErr := s.keyStore.CreateKey(txCtx, tx, PatientKeyScope, ev.PatientID); createErr != nil {
					if errors.Is(createErr, encryption.ErrKeyExists) || errors.Is(createErr, encryption.ErrKeyConflict) {
						return persistence.ErrConcurrencyConflict
					}
					if errors.Is(createErr, encryption.ErrKeyDestroyed) {
						return nil
					}
					return fmt.Errorf("create consultation patient key: %w", createErr)
				}
			} else if err != nil {
				return err
			}
			return nil
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.PrepareConsultation) string { return c.ConsultationID },
		domain.DecidePrepareConsultation,
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, cmd)
}

// Adapter returns a persistence.Adapter[domain.Consultation, any] for Start commands.
func (s *ConsultationStore) Adapter() persistence.Adapter[domain.Consultation, any] {
	return s.wrap(persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Consultation) ([]any, error)) error {
		return schemaiso.InTx(ctx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, loadErr := loadConsultationForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				state, ver = domain.InitialConsultation(id), 0
			} else if loadErr != nil {
				return loadErr
			}
			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := s.applyConsultationEventTx(txCtx, tx, ver, ev); err != nil {
					return err
				}
			}
			return nil
		})
	}))
}

// RecordNote serializes against erasure, encrypts note_text strictly via GetActiveKey, and inserts
// into consultation_notes routed through the store's persistence.Adapter seam.
func (s *ConsultationStore) RecordNote(ctx context.Context, cmd domain.RecordConsultationNote) error {
	var patientErased bool
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.Consultation) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			// Lock patient_privacy_records before consultations to match privacy_repo lock order (prevent 40P01).
			patientID, found, err := lookupConsultationPatientID(txCtx, tx, id)
			if err != nil {
				return err
			}
			if !found {
				return domain.ErrConsultationNotInProgress
			}
			erased, err := isPatientErasedForUpdate(txCtx, tx, patientID)
			if err != nil {
				return err
			}
			destroyed, err := s.keyStore.IsDestroyed(txCtx, tx, PatientKeyScope, patientID)
			if err != nil {
				return err
			}
			patientErased = erased || destroyed

			state, _, loadErr := loadConsultationForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				return domain.ErrConsultationNotInProgress
			}
			if loadErr != nil {
				return loadErr
			}

			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			ev := emitted[0].(eventsv1.ConsultationNoteRecorded)

			noteCT, err := s.encryptField(txCtx, tx, ev.PatientID, ev.NoteText)
			if err != nil {
				return err
			}
			_, err = tx.Exec(txCtx, `
				INSERT INTO consultations.consultation_notes (
					note_id, consultation_id, patient_id, clinician_id, note_text, redacted, recorded_at
				) VALUES ($1, $2, $3, $4, $5, FALSE, $6)
			`, cmd.NoteID, ev.ConsultationID, ev.PatientID, ev.ClinicianID, noteCT, ev.RecordedAt.UTC())
			return err
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.RecordConsultationNote) string { return c.ConsultationID },
		func(st domain.Consultation, c domain.RecordConsultationNote) ([]any, error) {
			c.PatientErased = patientErased
			return domain.DecideRecordConsultationNote(st, c)
		},
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, cmd)
}

// RecordOutcome serializes against erasure, encrypts optional outcome_summary strictly via GetActiveKey,
// appends a historical record to consultations.consultation_outcomes, and updates the current selection
// on consultations.consultations — all routed through the store's persistence.Adapter seam.
func (s *ConsultationStore) RecordOutcome(ctx context.Context, cmd domain.RecordConsultationOutcome) error {
	var patientErased bool
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.Consultation) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			// Lock patient_privacy_records before consultations to match privacy_repo lock order (prevent 40P01).
			patientID, found, err := lookupConsultationPatientID(txCtx, tx, id)
			if err != nil {
				return err
			}
			if !found {
				return domain.ErrConsultationNotInProgress
			}
			erased, err := isPatientErasedForUpdate(txCtx, tx, patientID)
			if err != nil {
				return err
			}
			destroyed, err := s.keyStore.IsDestroyed(txCtx, tx, PatientKeyScope, patientID)
			if err != nil {
				return err
			}
			patientErased = erased || destroyed

			state, ver, loadErr := loadConsultationForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				return domain.ErrConsultationNotInProgress
			}
			if loadErr != nil {
				return loadErr
			}

			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			ev := emitted[0].(eventsv1.ConsultationOutcomeRecorded)

			var summaryCT []byte
			if ev.OutcomeSummary != nil && *ev.OutcomeSummary != "" {
				summaryCT, err = s.encryptField(txCtx, tx, ev.PatientID, *ev.OutcomeSummary)
				if err != nil {
					return err
				}
			}
			if _, err := tx.Exec(txCtx, `
				INSERT INTO consultations.consultation_outcomes (
					outcome_id, consultation_id, patient_id, clinician_id, outcome_code, outcome_summary, redacted, recorded_at
				) VALUES ($1, $2, $3, $4, $5, $6, FALSE, $7)
			`, uuid.New().String(), ev.ConsultationID, ev.PatientID, ev.ClinicianID, ev.OutcomeCode, summaryCT, ev.RecordedAt.UTC()); err != nil {
				return err
			}
			tag, err := tx.Exec(txCtx, `
				UPDATE consultations.consultations
				SET outcome_code = $2, outcome_summary = $3, clinician_id = $4, version = version + 1
				WHERE consultation_id = $1 AND version = $5
			`, ev.ConsultationID, ev.OutcomeCode, summaryCT, ev.ClinicianID, ver)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return persistence.ErrConcurrencyConflict
			}
			return nil
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.RecordConsultationOutcome) string { return c.ConsultationID },
		func(st domain.Consultation, c domain.RecordConsultationOutcome) ([]any, error) {
			c.PatientErased = patientErased
			return domain.DecideRecordConsultationOutcome(st, c)
		},
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, cmd)
}

// Complete serializes against erasure, encrypts optional referral_notes strictly via GetActiveKey,
// updates consultations.consultations, and atomically writes consultations.integration.referral_requested.v1
// (zero PII — never referral_notes) to consultations.outbox when outcome is "referred".
func (s *ConsultationStore) Complete(ctx context.Context, cmd domain.CompleteConsultation) error {
	var patientErased bool
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.Consultation) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			// Lock patient_privacy_records before consultations to match privacy_repo lock order (prevent 40P01).
			patientID, found, err := lookupConsultationPatientID(txCtx, tx, id)
			if err != nil {
				return err
			}
			if !found {
				return domain.ErrConsultationNotInProgress
			}
			erased, err := isPatientErasedForUpdate(txCtx, tx, patientID)
			if err != nil {
				return err
			}
			destroyed, err := s.keyStore.IsDestroyed(txCtx, tx, PatientKeyScope, patientID)
			if err != nil {
				return err
			}
			patientErased = erased || destroyed

			state, ver, loadErr := loadConsultationForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				return domain.ErrConsultationNotInProgress
			}
			if loadErr != nil {
				return loadErr
			}

			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := s.applyConsultationEventTx(txCtx, tx, ver, ev); err != nil {
					return err
				}
			}
			return nil
		})
	}))

	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.CompleteConsultation) string { return c.ConsultationID },
		func(st domain.Consultation, c domain.CompleteConsultation) ([]any, error) {
			c.PatientErased = patientErased
			return domain.DecideCompleteConsultation(st, c)
		},
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, cmd)
}

func (s *ConsultationStore) encryptField(ctx context.Context, tx pgx.Tx, patientID, plaintext string) ([]byte, error) {
	// Never call CreateKey on write updates — fail closed if erased or missing.
	key, err := s.keyStore.GetActiveKey(ctx, tx, PatientKeyScope, patientID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, chkErr := s.keyStore.IsDestroyed(ctx, tx, PatientKeyScope, patientID)
		if chkErr != nil {
			return nil, chkErr
		}
		if destroyed {
			return nil, domain.ErrPatientPersonalDataErased
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	sessions := crypto.NewSessionCache(s.env)
	defer sessions.Close()
	sess, err := sessions.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	aad, err := messaging.BuildAAD(patientID, "Consultation", "consultations")
	if err != nil {
		return nil, err
	}
	return sess.Encrypt([]byte(plaintext), aad)
}

func lookupConsultationPatientID(ctx context.Context, tx pgx.Tx, consultationID string) (string, bool, error) {
	var patientID string
	err := tx.QueryRow(ctx, `
		SELECT patient_id FROM consultations.consultations WHERE consultation_id = $1
	`, consultationID).Scan(&patientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return patientID, true, nil
}

// isPatientErasedForUpdate ensures a lock row exists in consultations.patient_privacy_records
// before SELECT ... FOR UPDATE so first-time concurrent erasure serializes properly.
// Note: 001_consultations_schema.sql enforces CHECK (version > 0), so we seed version = 1.
func isPatientErasedForUpdate(ctx context.Context, tx pgx.Tx, patientID string) (bool, error) {
	if _, err := tx.Exec(ctx, `
		INSERT INTO consultations.patient_privacy_records (patient_id, erased, version)
		VALUES ($1, FALSE, 1)
		ON CONFLICT (patient_id) DO NOTHING
	`, patientID); err != nil {
		return false, err
	}
	var erased bool
	err := tx.QueryRow(ctx, `
		SELECT erased FROM consultations.patient_privacy_records WHERE patient_id = $1 FOR UPDATE
	`, patientID).Scan(&erased)
	return erased, err
}

func loadConsultationForUpdate(ctx context.Context, tx pgx.Tx, consultationID string) (domain.Consultation, int64, error) {
	var (
		c         domain.Consultation
		statusStr string
		ver       int64
	)
	err := tx.QueryRow(ctx, `
		SELECT consultation_id, queue_entry_id, patient_id, triage_priority, status, called_by,
		       clinician_id, outcome_code, referral_specialty, called_at, started_at, completed_at, version
		FROM consultations.consultations
		WHERE consultation_id = $1
		FOR UPDATE
	`, consultationID).Scan(
		&c.ConsultationID, &c.QueueEntryID, &c.PatientID, &c.TriagePriority, &statusStr, &c.CalledBy,
		&c.ClinicianID, &c.OutcomeCode, &c.ReferralSpecialty, &c.CalledAt, &c.StartedAt, &c.CompletedAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Consultation{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Consultation{}, 0, err
	}
	c.Status = domain.ConsultationStatus(statusStr)
	return c, ver, nil
}

func (s *ConsultationStore) applyConsultationEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, ev any) error {
	switch e := ev.(type) {
	case eventsv1.ConsultationStarted:
		tag, err := tx.Exec(ctx, `
			UPDATE consultations.consultations
			SET status = $2, clinician_id = $3, started_at = $4, version = version + 1
			WHERE consultation_id = $1 AND version = $5
		`, e.ConsultationID, string(domain.ConsultationStatusInProgress), e.ClinicianID, e.StartedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	case eventsv1.ConsultationCompleted:
		tag, err := tx.Exec(ctx, `
			UPDATE consultations.consultations
			SET status = $2, clinician_id = $3, completed_at = $4, version = version + 1
			WHERE consultation_id = $1 AND version = $5
		`, e.ConsultationID, string(domain.ConsultationStatusCompleted), e.ClinicianID, e.CompletedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	case eventsv2.ConsultationCompleted:
		var refNotesCT []byte
		if e.ReferralNotes != nil && *e.ReferralNotes != "" {
			var encErr error
			refNotesCT, encErr = s.encryptField(ctx, tx, e.PatientID, *e.ReferralNotes)
			if encErr != nil {
				return encErr
			}
		}
		tag, err := tx.Exec(ctx, `
			UPDATE consultations.consultations
			SET status = $2,
			    clinician_id = $3,
			    referral_specialty = $4,
			    referral_notes = $5,
			    completed_at = $6,
			    version = version + 1
			WHERE consultation_id = $1 AND version = $7
		`, e.ConsultationID, string(domain.ConsultationStatusCompleted), e.ClinicianID, e.ReferralSpecialty, refNotesCT, e.CompletedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	case eventsv1.ReferralRequested:
		return s.outbox.PublishReferralRequested(ctx, tx, e.ConsultationID, e.QueueEntryID, e.PatientID, e.ReferralSpecialty, e.RequestedBy, e.RequestedAt.UTC())
	default:
		return fmt.Errorf("unexpected consultation event type %T", ev)
	}
}
