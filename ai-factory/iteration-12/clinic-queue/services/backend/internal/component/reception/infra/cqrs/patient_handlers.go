package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	qryv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

// PatientHandlers wires Patient command and query handlers.
type PatientHandlers struct {
	pool            *pgxpool.Pool
	patientRepo     *cqrspostgres.EventRepository[any]
	patientSnapRepo *snapshot.Repository[domain.Patient]
	keyStore        *encryptionpg.Store
	cachingKeyring  *kek.CachingKeyring
	codec           *persistence.EventCodec
	hasher          *hash.HMACHasher
}

// NewPatientHandlers constructs PatientHandlers.
func NewPatientHandlers(
	pool *pgxpool.Pool,
	patientRepo *cqrspostgres.EventRepository[any],
	patientSnapRepo *snapshot.Repository[domain.Patient],
	keyStore *encryptionpg.Store,
	cachingKeyring *kek.CachingKeyring,
	codec *persistence.EventCodec,
	hasher *hash.HMACHasher,
) *PatientHandlers {
	return &PatientHandlers{
		pool:            pool,
		patientRepo:     patientRepo,
		patientSnapRepo: patientSnapRepo,
		keyStore:        keyStore,
		cachingKeyring:  cachingKeyring,
		codec:           codec,
		hasher:          hasher,
	}
}

// HandleRegisterPatient creates the patient DEK, checks email uniqueness, and appends PatientRegistered in one tx.
func (h *PatientHandlers) HandleRegisterPatient(ctx context.Context, cmd *cmdv1.RegisterPatient) error {
	pid, err := uuid.Parse(cmd.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return domain.ErrInvalidPatientDetails
	}
	registeredAt := tsOrNow(cmd.GetRegisteredAt())
	var emailPtr, phonePtr *string
	if cmd.Email != nil {
		e := *cmd.Email
		emailPtr = &e
	}
	if cmd.Phone != nil {
		p := *cmd.Phone
		phonePtr = &p
	}

	return cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := pid.String()
		destroyed, err := h.keyStore.IsDestroyed(ctx, tx, persistence.PatientPIIScope, streamID)
		if err != nil {
			return fmt.Errorf("check key destroyed: %w", err)
		}
		if destroyed {
			return domain.ErrPatientAlreadyErased
		}

		events, ver, err := h.patientRepo.LoadTx(ctx, tx, streamID)
		if err != nil {
			return fmt.Errorf("load patient stream: %w", err)
		}
		state := domain.InitialPatient(streamID)
		for _, ev := range events {
			state = domain.EvolvePatient(state, ev)
		}

		emailTaken := false
		if bidx := persistence.EmailBlindIndex(h.hasher, emailPtr); bidx != nil {
			var existingID string
			qErr := tx.QueryRow(ctx, `SELECT patient_id FROM reception.patient_profiles WHERE email_bidx = $1`, *bidx).Scan(&existingID)
			if qErr == nil {
				emailTaken = true
			} else if !errors.Is(qErr, pgx.ErrNoRows) {
				return fmt.Errorf("check duplicate email: %w", qErr)
			}
		}

		newEvents, err := domain.DecideRegisterPatient(state, domain.RegisterPatient{
			PatientID:     pid,
			FullName:      cmd.GetFullName(),
			Email:         emailPtr,
			Phone:         phonePtr,
			RegisteredAt:  registeredAt,
			EmailTaken:    emailTaken,
			IDAlreadyUsed: destroyed,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}

		if _, err := h.keyStore.CreateKey(ctx, tx, persistence.PatientPIIScope, streamID); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatientAlreadyErased
			}
			return fmt.Errorf("create patient DEK: %w", err)
		}
		if err := h.patientRepo.AppendTx(ctx, tx, streamID, ver, newEvents); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.ErrDuplicateEmail
			}
			return fmt.Errorf("append PatientRegistered: %w", err)
		}
		return nil
	})
}

// HandleErasePatientPersonalData erases the patient atomically (DEK destruction, snapshot delete,
// profile scrub) and invalidates the KEK cache strictly post-commit.
func (h *PatientHandlers) HandleErasePatientPersonalData(ctx context.Context, cmd *cmdv1.ErasePatientPersonalData) error {
	pid, err := uuid.Parse(cmd.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return domain.ErrPatientNotFound
	}
	erasedAt := tsOrNow(cmd.GetErasedAt())
	emitted := false

	err = cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		streamID := pid.String()
		var state domain.Patient
		var ver int64
		if h.patientSnapRepo != nil {
			res, err := h.patientSnapRepo.Load(ctx, tx, streamID)
			if err != nil {
				return fmt.Errorf("load patient snapshot/stream: %w", err)
			}
			state = res.State
			ver = res.StreamVersion
		} else {
			events, v, err := h.patientRepo.LoadTx(ctx, tx, streamID)
			if err != nil {
				return fmt.Errorf("load patient stream: %w", err)
			}
			state = domain.InitialPatient(streamID)
			for _, ev := range events {
				state = domain.EvolvePatient(state, ev)
			}
			ver = v
		}
		newEvents, err := domain.DecideErasePatientPersonalData(state, domain.ErasePatientPersonalData{
			PatientID: pid,
			ErasedAt:  erasedAt,
		})
		if err != nil {
			return err
		}
		if len(newEvents) == 0 {
			return nil
		}
		if err := h.patientRepo.AppendTx(ctx, tx, streamID, ver, newEvents); err != nil {
			return fmt.Errorf("append PatientPersonalDataErased: %w", err)
		}
		emitted = true
		return nil
	})
	if err != nil {
		return err
	}
	if emitted && h.cachingKeyring != nil {
		h.cachingKeyring.Invalidate()
	}
	return nil
}

// HandleGetPatient reads a patient profile inside an explicit read-only transaction.
// Erased patients return redacted zero values with erased=true.
func (h *PatientHandlers) HandleGetPatient(ctx context.Context, q *qryv1.GetPatient) (*qryv1.PatientView, error) {
	pid, err := uuid.Parse(q.GetPatientId())
	if err != nil || pid == uuid.Nil() {
		return nil, public.ErrNotFound
	}
	var view *qryv1.PatientView
	err = cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		var (
			id           string
			fullNameCT   []byte
			emailCT      []byte
			phoneCT      []byte
			erased       bool
			registeredAt time.Time
			erasedAt     *time.Time
		)
		qErr := tx.QueryRow(ctx, `
			SELECT patient_id, full_name_ct, email_ct, phone_ct, erased, registered_at, erased_at
			FROM reception.patient_profiles
			WHERE patient_id = $1
		`, pid.String()).Scan(&id, &fullNameCT, &emailCT, &phoneCT, &erased, &registeredAt, &erasedAt)
		if errors.Is(qErr, pgx.ErrNoRows) {
			return public.ErrNotFound
		}
		if qErr != nil {
			return fmt.Errorf("query patient_profiles: %w", qErr)
		}

		res := &qryv1.PatientView{
			PatientId:    id,
			Erased:       erased,
			RegisteredAt: timestamppb.New(registeredAt.UTC()),
		}
		if erasedAt != nil {
			res.ErasedAt = timestamppb.New(erasedAt.UTC())
		}
		if !erased {
			sessions := persistence.NewSessionCache(h.codec.KeyStore(), h.codec.Envelope())
			defer sessions.Close()
			dep := persistence.FieldDep{DB: tx, Sessions: sessions}

			fn, err := persistence.DecryptRawString(ctx, dep, id, fullNameCT, []byte("reception:profile:"+id+":full_name"))
			if err != nil {
				return err
			}
			res.FullName = fn

			if len(emailCT) > 0 {
				em, err := persistence.DecryptRawString(ctx, dep, id, emailCT, []byte("reception:profile:"+id+":email"))
				if err != nil {
					return err
				}
				if em != "" {
					res.Email = &em
				}
			}
			if len(phoneCT) > 0 {
				ph, err := persistence.DecryptRawString(ctx, dep, id, phoneCT, []byte("reception:profile:"+id+":phone"))
				if err != nil {
					return err
				}
				if ph != "" {
					res.Phone = &ph
				}
			}
		}
		view = res
		return nil
	})
	return view, err
}

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}
