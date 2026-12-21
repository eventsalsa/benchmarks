package persistence

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// KioskSessionStreamType is the event store stream partition for KioskSession aggregates.
const KioskSessionStreamType = "KioskSession"

type kioskSessionSnapshotWire struct {
	KioskID string `json:"kiosk_id"`
	Issued  bool   `json:"issued"`
	Active  bool   `json:"active"`
	Version int64  `json:"version"`
}

func kioskSessionSnapshotCodec() snapshot.Codec[domain.KioskSession] {
	return snapshot.FuncCodec(
		func(
			_ context.Context,
			_ pgx.Tx,
			meta snapshot.PayloadMeta,
			state domain.KioskSession,
		) ([]byte, error) {
			return json.Marshal(kioskSessionSnapshotWire{
				KioskID: state.KioskID,
				Issued:  state.Issued,
				Active:  state.Active,
				Version: meta.StreamVersion,
			})
		},
		func(
			_ context.Context,
			_ pgx.Tx,
			meta snapshot.PayloadMeta,
			payload []byte,
		) (domain.KioskSession, error) {
			var wire kioskSessionSnapshotWire
			if err := json.Unmarshal(payload, &wire); err != nil {
				return domain.KioskSession{}, err
			}
			kioskID := wire.KioskID
			if kioskID == "" {
				kioskID = meta.StreamID
			}
			return domain.KioskSession{
				KioskID: kioskID,
				Issued:  wire.Issued,
				Active:  wire.Active,
			}, nil
		},
	)
}

func newKioskSessionSnapshotConfig() snapshot.RepositoryConfig[domain.KioskSession] {
	return snapshot.RepositoryConfig[domain.KioskSession]{
		Codec:       kioskSessionSnapshotCodec(),
		Initializer: domain.InitialKioskSession,
		ApplyBatch: func(
			_ context.Context,
			_ pgx.Tx,
			state domain.KioskSession,
			events []store.PersistedEvent,
		) (domain.KioskSession, error) {
			for i := range events {
				switch events[i].EventType {
				case "KioskTokenIssued":
					var payload struct {
						KioskID  string    `json:"kiosk_id"`
						IssuedAt time.Time `json:"issued_at"`
					}
					if err := json.Unmarshal(events[i].Payload, &payload); err != nil {
						return state, err
					}
					state = domain.EvolveKioskSession(state, eventsv1.KioskTokenIssued{
						KioskID:  payload.KioskID,
						IssuedAt: payload.IssuedAt,
					})
				case "KioskTokenRevoked":
					var payload struct {
						KioskID   string    `json:"kiosk_id"`
						RevokedAt time.Time `json:"revoked_at"`
					}
					if err := json.Unmarshal(events[i].Payload, &payload); err != nil {
						return state, err
					}
					state = domain.EvolveKioskSession(state, eventsv1.KioskTokenRevoked{
						KioskID:   payload.KioskID,
						RevokedAt: payload.RevokedAt,
					})
				}
			}
			return state, nil
		},
		StreamType:             KioskSessionStreamType,
		SchemaVersion:          1,
		SkipStreamVerification: true,
	}
}
