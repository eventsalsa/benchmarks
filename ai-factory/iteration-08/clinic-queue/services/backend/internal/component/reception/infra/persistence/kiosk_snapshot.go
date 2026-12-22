package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
)

type kioskSnapshotDTO struct {
	KioskID string `json:"kiosk_id"`
	Token   string `json:"token"`
	Active  bool   `json:"active"`
	Purged  bool   `json:"purged"`
}

type kioskSnapshotCodec struct {
	keys *Keys
}

// NewKioskSnapshotCodec returns a rotatable snapshot codec pinning token key versions.
func NewKioskSnapshotCodec(keys *Keys) snapshot.Codec[domain.KioskTokenState] {
	return &kioskSnapshotCodec{keys: keys}
}

func (c *kioskSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	state domain.KioskTokenState,
) ([]byte, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	token, err := c.keys.EncodeField(ctx, tx, sessions, KioskKeyScope, state.KioskID, "snapshot_token", state.Token)
	if err != nil {
		return nil, err
	}
	return json.Marshal(kioskSnapshotDTO{
		KioskID: state.KioskID,
		Token:   token,
		Active:  state.Active,
		Purged:  state.Purged,
	})
}

func (c *kioskSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	payload []byte,
) (domain.KioskTokenState, error) {
	var dto kioskSnapshotDTO
	if err := json.Unmarshal(payload, &dto); err != nil {
		return domain.KioskTokenState{}, err
	}
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	token, err := c.keys.DecodeField(ctx, tx, sessions, KioskKeyScope, dto.KioskID, "snapshot_token", dto.Token, true)
	if err != nil {
		return domain.KioskTokenState{}, err
	}
	return domain.KioskTokenState{
		KioskID: dto.KioskID,
		Token:   token,
		Active:  dto.Active,
		Purged:  dto.Purged,
	}, nil
}

func newKioskSnapshotRepository(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*snapshot.Repository[domain.KioskTokenState], error) {
	return snapshot.NewRepository[domain.KioskTokenState](
		reader,
		snapshotStore,
		snapshot.RepositoryConfig[domain.KioskTokenState]{
			StreamType:  "kiosk_token",
			Codec:       NewKioskSnapshotCodec(keys),
			Initializer: domain.InitialKioskToken,
			ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.KioskTokenState, events []store.PersistedEvent) (domain.KioskTokenState, error) {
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
					state = domain.EvolveKioskToken(state, event)
				}
				return state, nil
			},
			Transformers:           []snapshot.PayloadTransformer{snapshot.Gzip()},
			SchemaVersion:          1,
			SkipStreamVerification: true,
		},
	)
}
