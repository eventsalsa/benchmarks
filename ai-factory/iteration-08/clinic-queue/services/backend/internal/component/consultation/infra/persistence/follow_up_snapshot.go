package persistence

import (
	"context"
	"encoding/json"
	"time"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain"
)

type followUpSnapshotDTO struct {
	FollowUpID     string    `json:"follow_up_id"`
	PatientID      string    `json:"patient_id"`
	ConsultationID string    `json:"consultation_id"`
	Reason         string    `json:"reason"`
	ScheduledFor   time.Time `json:"scheduled_for"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	Scheduled      bool      `json:"scheduled"`
}

type followUpSnapshotCodec struct {
	keys *Keys
}

// NewFollowUpSnapshotCodec returns a cross-subject snapshot codec encrypting the follow-up reason
// with the referenced patient's erasable key.
func NewFollowUpSnapshotCodec(keys *Keys) snapshot.Codec[domain.FollowUpState] {
	return &followUpSnapshotCodec{keys: keys}
}

func (c *followUpSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	state domain.FollowUpState,
) ([]byte, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	reason, err := c.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, state.PatientID, "snapshot_reason", state.Reason)
	if err != nil {
		return nil, err
	}
	return json.Marshal(followUpSnapshotDTO{
		FollowUpID:     state.FollowUpID,
		PatientID:      state.PatientID,
		ConsultationID: state.ConsultationID,
		Reason:         reason,
		ScheduledFor:   state.ScheduledFor,
		ScheduledAt:    state.ScheduledAt,
		Scheduled:      state.Scheduled,
	})
}

func (c *followUpSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	payload []byte,
) (domain.FollowUpState, error) {
	var dto followUpSnapshotDTO
	if err := json.Unmarshal(payload, &dto); err != nil {
		return domain.FollowUpState{}, err
	}
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	reason, err := c.keys.DecodeField(ctx, tx, sessions, PatientKeyScope, dto.PatientID, "snapshot_reason", dto.Reason)
	if err != nil {
		return domain.FollowUpState{}, err
	}
	return domain.FollowUpState{
		FollowUpID:     dto.FollowUpID,
		PatientID:      dto.PatientID,
		ConsultationID: dto.ConsultationID,
		Reason:         reason,
		ScheduledFor:   dto.ScheduledFor,
		ScheduledAt:    dto.ScheduledAt,
		Scheduled:      dto.Scheduled,
	}, nil
}

func newFollowUpSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.FollowUpState], error) {
	return snapshot.NewRepository[domain.FollowUpState](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.FollowUpState]{
			StreamType:  "follow_up",
			Codec:       NewFollowUpSnapshotCodec(keys),
			Initializer: domain.InitialFollowUp,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.FollowUpState, events []store.PersistedEvent) (domain.FollowUpState, error) {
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
					state = domain.EvolveFollowUp(state, event)
				}
				return state, nil
			},
			Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip()},
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
}

// NewFollowUpSnapshotRepository constructs the encrypted follow-up snapshot repository.
func NewFollowUpSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.FollowUpState], error) {
	return newFollowUpSnapshotRepository(reader, snapshotStore, keys)
}
