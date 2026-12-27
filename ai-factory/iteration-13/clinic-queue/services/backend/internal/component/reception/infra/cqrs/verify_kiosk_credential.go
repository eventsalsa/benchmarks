package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// NewVerifyKioskCredentialHandler verifies kiosk credentials using constant-time HMAC comparison.
func NewVerifyKioskCredentialHandler(
	adapter persistence.Adapter[domain.KioskCredential, any],
	hasher *reccrypto.KioskSecretHasher,
) (command.Handler[*commandsv1.VerifyKioskCredential], error) {
	return handlerFunc[*commandsv1.VerifyKioskCredential](func(ctx context.Context, cmd *commandsv1.VerifyKioskCredential) error {
		if cmd == nil {
			return domain.ErrCredentialNotFound
		}
		if _, err := uuid.Parse(cmd.GetCredentialId()); err != nil {
			return domain.ErrCredentialNotFound
		}
		h, err := persistence.NewCommandHandler(
			adapter,
			func(c *commandsv1.VerifyKioskCredential) string { return c.GetCredentialId() },
			func(s domain.KioskCredential, c *commandsv1.VerifyKioskCredential) ([]any, error) {
				verifiedAt := time.Now().UTC()
				if c.GetVerifiedAt() != nil {
					verifiedAt = c.GetVerifiedAt().AsTime().UTC()
				}
				matched := hasher.Verify(c.GetSecret(), s.VerifierHash)
				emitted, decErr := domain.DecideVerifyKioskCredential(s, domain.VerifyKioskCredential{
					CredentialID:  c.GetCredentialId(),
					SecretMatches: matched,
					VerifiedAt:    verifiedAt,
				})
				if decErr == nil {
					public.SetVerifyOutcome(ctx, matched)
				}
				return emitted, decErr
			},
		)
		if err != nil {
			return err
		}
		return h.Handle(ctx, cmd)
	}), nil
}
