// Package reactors implements consumer.Reactor policy drivers and outbound relays for reception.
package reactors

import (
	"context"
	"fmt"
	"log/slog"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// KioskErasurePolicyReactor dispatches RevokeKioskCredential for each active credential
// belonging to a patient whose personal data was erased.
type KioskErasurePolicyReactor struct {
	pool     *pgxpool.Pool
	redacted *persistence.Codec[struct{}]
	cmdBus   *command.Bus
	logger   *slog.Logger
}

// NewKioskErasurePolicyReactor constructs a KioskErasurePolicyReactor.
func NewKioskErasurePolicyReactor(
	pool *pgxpool.Pool,
	redacted *persistence.Codec[struct{}],
	cmdBus *command.Bus,
	logger *slog.Logger,
) *KioskErasurePolicyReactor {
	if logger == nil {
		logger = slog.Default()
	}
	return &KioskErasurePolicyReactor{
		pool:     pool,
		redacted: redacted,
		cmdBus:   cmdBus,
		logger:   logger,
	}
}

// Name returns the unique consumer reactor name.
func (r *KioskErasurePolicyReactor) Name() string {
	return "reception.kiosk_erasure_policy"
}

// React handles PatientPersonalDataErased events and dispatches RevokeKioskCredential commands.
func (r *KioskErasurePolicyReactor) React(ctx context.Context, pe store.PersistedEvent) error {
	if pe.StreamType != domain.PatientStreamType || pe.EventType != "PatientPersonalDataErased" {
		return nil
	}
	decoded, err := r.redacted.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("decode PatientPersonalDataErased: %w", err)
	}
	ev, ok := decoded.(eventsv1.PatientPersonalDataErased)
	if !ok {
		return nil
	}
	activeIDs, err := reccqrs.ListActiveCredentialIDs(ctx, r.pool, ev.PatientID)
	if err != nil {
		return fmt.Errorf("list active kiosk credentials: %w", err)
	}
	cmds := domain.KioskErasurePolicy(ev, activeIDs)
	for _, cmd := range cmds {
		if err := r.cmdBus.Dispatch(ctx, cmd); err != nil {
			if command.IsRejected(err) {
				r.logger.Warn("kiosk erasure revocation rejected",
					"patient_id", ev.PatientID.String(),
					"credential_id", cmd.CredentialID.String(),
					"reason", err.Error(),
				)
				continue
			}
			return fmt.Errorf("dispatch RevokeKioskCredential %s: %w", cmd.CredentialID, err)
		}
		r.logger.Info("revoked kiosk credential on patient erasure",
			"patient_id", ev.PatientID.String(),
			"credential_id", cmd.CredentialID.String(),
		)
	}
	return nil
}
