package cqrs

import (
	"strings"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func NewRotateKioskCredentialHandler(bundle *recpersistence.Bundle) command.Handler[publiccommands.RotateKioskCredential] {
	inner := persistence.MustNewCommandHandler[domain.KioskCredentialState, any, domain.RotateKioskCredential](
		kioskCredentialAdapter(bundle),
		func(c domain.RotateKioskCredential) string { return strings.TrimSpace(c.CredentialID) },
		domain.DecideRotateKioskCredential,
	)
	return &translatedHandler[publiccommands.RotateKioskCredential, domain.RotateKioskCredential]{
		toDomain: func(c publiccommands.RotateKioskCredential) domain.RotateKioskCredential {
			return domain.RotateKioskCredential{CredentialID: c.CredentialID, SecretHash: c.SecretHash, RotatedAt: c.RotatedAt}
		},
		inner: inner,
	}
}
