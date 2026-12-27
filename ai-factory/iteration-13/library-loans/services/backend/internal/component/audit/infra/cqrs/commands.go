package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
)

// RegisterCommands registers the internal RecordLoanReturnAudit command handler onto bus.
func RegisterCommands(bus *command.Bus, adapter persistence.Adapter[domain.AuditEntry, any]) error {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RecordLoanReturnAudit) string { return cmd.AuditID },
		domain.DecideRecordLoanReturnAudit,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, h)
}
