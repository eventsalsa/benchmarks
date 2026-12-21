package persistence

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
)

type followUpSnapshotWire struct {
	FollowUpID     string          `json:"follow_up_id"`
	ConsultationID string          `json:"consultation_id"`
	PatientID      string          `json:"patient_id"`
	ScheduledFor   time.Time       `json:"scheduled_for"`
	Instructions   json.RawMessage `json:"instructions"`
	ScheduledAt    time.Time       `json:"scheduled_at"`
	ReasonCode     string          `json:"reason_code"`
	CancelledAt    time.Time       `json:"cancelled_at"`
	Status         string          `json:"status"`
	Scheduled      bool            `json:"scheduled"`
	Cancelled      bool            `json:"cancelled"`
}

type followUpSnapshotCodec struct {
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

func NewFollowUpSnapshotCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) snapshot.Codec[domain.FollowUp] {
	return &followUpSnapshotCodec{keyStore: keyStore, env: env}
}

func (c *followUpSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	meta snapshot.PayloadMeta,
	state domain.FollowUp,
) ([]byte, error) {
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	followUpID := state.FollowUpID
	if followUpID == "" {
		followUpID = meta.StreamID
	}
	instructions, err := deps.encryptField(
		ctx,
		"patient",
		state.PatientID,
		snapshotFieldAAD(meta.StreamType, "instructions"),
		state.Instructions,
	)
	if err != nil {
		return nil, err
	}
	return json.Marshal(followUpSnapshotWire{
		FollowUpID:     followUpID,
		ConsultationID: state.ConsultationID,
		PatientID:      state.PatientID,
		ScheduledFor:   state.ScheduledFor,
		Instructions:   instructions,
		ScheduledAt:    state.ScheduledAt,
		ReasonCode:     state.ReasonCode,
		CancelledAt:    state.CancelledAt,
		Status:         string(state.Status),
		Scheduled:      state.Scheduled,
		Cancelled:      state.Cancelled,
	})
}

func (c *followUpSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	meta snapshot.PayloadMeta,
	payload []byte,
) (domain.FollowUp, error) {
	var wire followUpSnapshotWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		var zero domain.FollowUp
		return zero, err
	}
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	followUpID := wire.FollowUpID
	if followUpID == "" {
		followUpID = meta.StreamID
	}
	instructions, err := deps.decryptField(
		ctx,
		"patient",
		wire.PatientID,
		snapshotFieldAAD(meta.StreamType, "instructions"),
		wire.Instructions,
		true,
	)
	if err != nil {
		return domain.FollowUp{}, err
	}
	return domain.FollowUp{
		FollowUpID:     followUpID,
		ConsultationID: wire.ConsultationID,
		PatientID:      wire.PatientID,
		ScheduledFor:   wire.ScheduledFor,
		Instructions:   instructions,
		ScheduledAt:    wire.ScheduledAt,
		ReasonCode:     wire.ReasonCode,
		CancelledAt:    wire.CancelledAt,
		Status:         domain.FollowUpStatus(wire.Status),
		Scheduled:      wire.Scheduled,
		Cancelled:      wire.Cancelled,
	}, nil
}
