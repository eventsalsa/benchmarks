package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// NewRevokeKioskCredentialHandler revokes kiosk credentials from public command dispatch.
func NewRevokeKioskCredentialHandler(adapter persistence.Adapter[domain.KioskCredential, any]) (command.Handler[*commandsv1.RevokeKioskCredential], error) {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.RevokeKioskCredential) string { return cmd.GetCredentialId() },
		func(s domain.KioskCredential, cmd *commandsv1.RevokeKioskCredential) ([]any, error) {
			revokedAt := time.Now().UTC()
			if cmd.GetRevokedAt() != nil {
				revokedAt = cmd.GetRevokedAt().AsTime().UTC()
			}
			return domain.DecideRevokeKioskCredential(s, domain.RevokeKioskCredential{
				CredentialID: cmd.GetCredentialId(),
				Reason:       cmd.GetReason(),
				RevokedAt:    revokedAt,
			})
		},
	)
	if err != nil {
		return nil, err
	}
	return handlerFunc[*commandsv1.RevokeKioskCredential](func(ctx context.Context, cmd *commandsv1.RevokeKioskCredential) error {
		if cmd == nil {
			return domain.ErrCredentialNotFound
		}
		if _, err := uuid.Parse(cmd.GetCredentialId()); err != nil {
			return domain.ErrCredentialNotFound
		}
		return h.Handle(ctx, cmd)
	}), nil
}

// NewRevokeKioskCredentialPolicyHandler revokes kiosk credentials from internal policies.
func NewRevokeKioskCredentialPolicyHandler(adapter persistence.Adapter[domain.KioskCredential, any]) (command.Handler[domain.RevokeKioskCredential], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RevokeKioskCredential) string { return cmd.CredentialID },
		domain.DecideRevokeKioskCredential,
	)
}
