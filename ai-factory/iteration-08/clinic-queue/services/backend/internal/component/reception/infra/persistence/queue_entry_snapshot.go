package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
)

type queueEntrySnapshotDTO struct {
	QueueEntryID string `json:"queue_entry_id"`
	PatientID    string `json:"patient_id"`
	DisplayName  string `json:"display_name"`
	Reason       string `json:"reason"`
	Room         string `json:"room"`
	CheckedIn    bool   `json:"checked_in"`
	Called       bool   `json:"called"`
	Cancelled    bool   `json:"cancelled"`
	NoShow       bool   `json:"no_show"`
}

type queueEntrySnapshotCodec struct {
	keys *Keys
}

// NewQueueEntrySnapshotCodec returns a cross-subject snapshot codec encrypting queue PII
// with the referenced patient's erasable key.
func NewQueueEntrySnapshotCodec(keys *Keys) snapshot.Codec[domain.QueueEntryState] {
	return &queueEntrySnapshotCodec{keys: keys}
}

func (c *queueEntrySnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	state domain.QueueEntryState,
) ([]byte, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	displayName, err := c.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, state.PatientID, "snapshot_display_name", state.DisplayName)
	if err != nil {
		return nil, err
	}
	reason, err := c.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, state.PatientID, "snapshot_reason", state.Reason)
	if err != nil {
		return nil, err
	}
	return json.Marshal(queueEntrySnapshotDTO{
		QueueEntryID: state.QueueEntryID,
		PatientID:    state.PatientID,
		DisplayName:  displayName,
		Reason:       reason,
		Room:         state.Room,
		CheckedIn:    state.CheckedIn,
		Called:       state.Called,
		Cancelled:    state.Cancelled,
		NoShow:       state.NoShow,
	})
}

func (c *queueEntrySnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	payload []byte,
) (domain.QueueEntryState, error) {
	var dto queueEntrySnapshotDTO
	if err := json.Unmarshal(payload, &dto); err != nil {
		return domain.QueueEntryState{}, err
	}
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	displayName, err := c.keys.DecodeField(ctx, tx, sessions, PatientKeyScope, dto.PatientID, "snapshot_display_name", dto.DisplayName, false)
	if err != nil {
		return domain.QueueEntryState{}, err
	}
	reason, err := c.keys.DecodeField(ctx, tx, sessions, PatientKeyScope, dto.PatientID, "snapshot_reason", dto.Reason, false)
	if err != nil {
		return domain.QueueEntryState{}, err
	}
	return domain.QueueEntryState{
		QueueEntryID: dto.QueueEntryID,
		PatientID:    dto.PatientID,
		DisplayName:  displayName,
		Reason:       reason,
		Room:         dto.Room,
		CheckedIn:    dto.CheckedIn,
		Called:       dto.Called,
		Cancelled:    dto.Cancelled,
		NoShow:       dto.NoShow,
	}, nil
}

func newQueueEntrySnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.QueueEntryState], error) {
	return snapshot.NewRepository[domain.QueueEntryState](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.QueueEntryState]{
			StreamType:  "queue_entry",
			Codec:       NewQueueEntrySnapshotCodec(keys),
			Initializer: domain.InitialQueueEntry,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.QueueEntryState, events []store.PersistedEvent) (domain.QueueEntryState, error) {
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
					state = domain.EvolveQueueEntry(state, event)
				}
				return state, nil
			},
			Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip()},
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
}
