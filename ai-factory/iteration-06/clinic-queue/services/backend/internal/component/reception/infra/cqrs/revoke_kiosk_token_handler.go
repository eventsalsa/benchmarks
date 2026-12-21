package cqrs

import (
	"context"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// RevokeKioskTokenHandler handles public RevokeKioskToken commands.
type RevokeKioskTokenHandler struct {
	repo              *persistence.KioskRepository
	invalidateKeyring func()
}

// NewRevokeKioskTokenHandler constructs the RevokeKioskToken command handler.
func NewRevokeKioskTokenHandler(
	repo *persistence.KioskRepository,
	invalidateKeyring func(),
) *RevokeKioskTokenHandler {
	if repo == nil {
		panic("reception cqrs: kiosk repository is required")
	}
	return &RevokeKioskTokenHandler{repo: repo, invalidateKeyring: invalidateKeyring}
}

// Handle revokes an active kiosk token and invalidates the keyring cache
// strictly after the revocation transaction commits.
func (h *RevokeKioskTokenHandler) Handle(ctx context.Context, cmd *commands.RevokeKioskToken) error {
	kioskID, ok := canonicalUUID(cmd.GetKioskId())
	if !ok {
		return public.ErrKioskSessionNotFound
	}
	exec, err := h.repo.Execute(ctx, kioskID, func(state domain.KioskSession) ([]any, error) {
		return domain.DecideRevokeKioskToken(state, domain.RevokeKioskToken{
			KioskID:   kioskID,
			RevokedAt: timeOrNow(cmd.GetRevokedAt()),
		})
	}, persistence.KioskHooks{})
	if err != nil {
		return MapError(err)
	}
	if exec.Emitted && h.invalidateKeyring != nil {
		h.invalidateKeyring()
	}
	return nil
}
