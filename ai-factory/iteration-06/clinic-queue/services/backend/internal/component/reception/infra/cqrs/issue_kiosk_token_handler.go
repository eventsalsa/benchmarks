package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"clinicqueue/internal/component/reception/domain"
	"clinicqueue/internal/component/reception/infra/persistence"
	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/commands"
)

// IssueKioskTokenHandler handles public IssueKioskToken commands.
type IssueKioskTokenHandler struct {
	repo *persistence.KioskRepository
	keys *encryptionpostgres.Store
}

// NewIssueKioskTokenHandler constructs the IssueKioskToken command handler.
func NewIssueKioskTokenHandler(
	repo *persistence.KioskRepository,
	keys *encryptionpostgres.Store,
) *IssueKioskTokenHandler {
	if repo == nil || keys == nil {
		panic("reception cqrs: kiosk repository and keystore are required")
	}
	return &IssueKioskTokenHandler{repo: repo, keys: keys}
}

// Handle validates the issue command, then creates or rotates the kiosk scope
// DEK before appending KioskTokenIssued with the active key version.
func (h *IssueKioskTokenHandler) Handle(ctx context.Context, cmd *commands.IssueKioskToken) error {
	kioskID, ok := canonicalUUID(cmd.GetKioskId())
	if !ok {
		return public.ErrInvalidKioskToken
	}
	_, err := h.repo.Execute(ctx, kioskID, func(state domain.KioskSession) ([]any, error) {
		return domain.DecideIssueKioskToken(state, domain.IssueKioskToken{
			KioskID:     kioskID,
			TokenSecret: cmd.GetTokenSecret(),
			IssuedAt:    timeOrNow(cmd.GetIssuedAt()),
		})
	}, persistence.KioskHooks{
		BeforeAppend: func(ctx context.Context, tx pgx.Tx, id string) error {
			_, err := h.keys.GetActiveKey(ctx, tx, persistence.KioskTokenScope, id)
			switch {
			case err == nil:
				_, err = h.keys.RotateKey(ctx, tx, persistence.KioskTokenScope, id)
				return err
			case errors.Is(err, encryption.ErrKeyNotFound):
				_, err = h.keys.CreateKey(ctx, tx, persistence.KioskTokenScope, id)
				return err
			default:
				return err
			}
		},
	})
	return MapError(err)
}
