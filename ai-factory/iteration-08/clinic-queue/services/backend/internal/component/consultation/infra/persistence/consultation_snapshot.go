package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain"
)

type consultationSnapshotDTO struct {
	ConsultationID     string   `json:"consultation_id"`
	PatientID          string   `json:"patient_id"`
	Room               string   `json:"room"`
	PatientDisplayName string   `json:"patient_display_name"`
	Notes              []string `json:"notes"`
	Started            bool     `json:"started"`
	Completed          bool     `json:"completed"`
	Erased             bool     `json:"erased"`
}

type consultationSnapshotCodec struct {
	keys *Keys
}

// NewConsultationSnapshotCodec returns a cross-subject snapshot codec encrypting patient fields.
func NewConsultationSnapshotCodec(keys *Keys) snapshot.Codec[domain.ConsultationState] {
	return &consultationSnapshotCodec{keys: keys}
}

func (c *consultationSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	state domain.ConsultationState,
) ([]byte, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	displayName, err := c.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, state.PatientID, "snapshot_display_name", state.PatientDisplayName)
	if err != nil {
		return nil, err
	}
	notes := make([]string, 0, len(state.Notes))
	for _, note := range state.Notes {
		encrypted, err := c.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, state.PatientID, "snapshot_note", note)
		if err != nil {
			return nil, err
		}
		notes = append(notes, encrypted)
	}
	return json.Marshal(consultationSnapshotDTO{
		ConsultationID:     state.ConsultationID,
		PatientID:          state.PatientID,
		Room:               state.Room,
		PatientDisplayName: displayName,
		Notes:              notes,
		Started:            state.Started,
		Completed:          state.Completed,
		Erased:             state.Erased,
	})
}

func (c *consultationSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	payload []byte,
) (domain.ConsultationState, error) {
	var dto consultationSnapshotDTO
	if err := json.Unmarshal(payload, &dto); err != nil {
		return domain.ConsultationState{}, err
	}
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	displayName, err := c.keys.DecodeField(ctx, tx, sessions, PatientKeyScope, dto.PatientID, "snapshot_display_name", dto.PatientDisplayName)
	if err != nil {
		return domain.ConsultationState{}, err
	}
	notes := make([]string, 0, len(dto.Notes))
	for _, note := range dto.Notes {
		decrypted, err := c.keys.DecodeField(ctx, tx, sessions, PatientKeyScope, dto.PatientID, "snapshot_note", note)
		if err != nil {
			return domain.ConsultationState{}, err
		}
		notes = append(notes, decrypted)
	}
	return domain.ConsultationState{
		ConsultationID:     dto.ConsultationID,
		PatientID:          dto.PatientID,
		Room:               dto.Room,
		PatientDisplayName: displayName,
		Notes:              notes,
		Started:            dto.Started,
		Completed:          dto.Completed,
		Erased:             dto.Erased,
	}, nil
}

func newConsultationSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.ConsultationState], error) {
	return snapshot.NewRepository[domain.ConsultationState](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.ConsultationState]{
			StreamType:  "consultation",
			Codec:       NewConsultationSnapshotCodec(keys),
			Initializer: domain.InitialConsultation,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.ConsultationState, events []store.PersistedEvent) (domain.ConsultationState, error) {
				decoder, err := NewEventDecoder(keys, tx)
				if err != nil {
					return state, err
				}
				defer decoder.Close()
				for _, pe := range events {
					event, err := decoder.Decode(ctx, pe)
					if err != nil {
						return state, err
					}
					state = domain.EvolveConsultation(state, event)
				}
				return state, nil
			},
			Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip()},
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
}

// NewSnapshotRepository constructs the encrypted consultation snapshot repository.
func NewSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.ConsultationState], error) {
	return newConsultationSnapshotRepository(reader, snapshotStore, keys)
}
