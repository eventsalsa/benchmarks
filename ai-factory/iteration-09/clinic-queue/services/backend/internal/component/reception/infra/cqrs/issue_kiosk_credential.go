package cqrs

import (
	"strings"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func NewIssueKioskCredentialHandler(bundle *recpersistence.Bundle) command.Handler[publiccommands.IssueKioskCredential] {
	inner := persistence.MustNewCommandHandler[domain.KioskCredentialState, any, domain.IssueKioskCredential](
		kioskCredentialAdapter(bundle),
		func(c domain.IssueKioskCredential) string { return strings.TrimSpace(c.CredentialID) },
		domain.DecideIssueKioskCredential,
	)
	return &translatedHandler[publiccommands.IssueKioskCredential, domain.IssueKioskCredential]{
		toDomain: func(c publiccommands.IssueKioskCredential) domain.IssueKioskCredential {
			return domain.IssueKioskCredential{
				CredentialID: c.CredentialID,
				KioskID:      c.KioskID,
				LocationID:   c.LocationID,
				SecretHash:   c.SecretHash,
				KeyVersion:   1,
				IssuedAt:     c.IssuedAt,
			}
		},
		inner: inner,
	}
}
