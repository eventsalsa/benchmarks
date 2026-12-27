package cqrs

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/billing/domain"
	pubcmds "github.com/example/library-loans/services/backend/internal/component/billing/public/commands/v1"
)

// RegisterCommands registers billing public and internal policy command handlers onto bus.
func RegisterCommands(bus *command.Bus, adapter persistence.Adapter[domain.Fine, any]) error {
	assessH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.AssessLateFee) string { return cmd.FineID },
		domain.DecideAssessLateFee,
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, assessH); err != nil {
		return err
	}

	payH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.PayFine) string { return cmd.GetFineId() },
		func(s domain.Fine, cmd *pubcmds.PayFine) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetPaidAt() != nil {
				at = cmd.GetPaidAt().AsTime().UTC()
			}
			return domain.DecidePayFine(s, domain.PayFine{
				FineID: cmd.GetFineId(),
				PaidAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, payH); err != nil {
		return err
	}

	waiveH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.WaiveFine) string { return cmd.GetFineId() },
		func(s domain.Fine, cmd *pubcmds.WaiveFine) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetWaivedAt() != nil {
				at = cmd.GetWaivedAt().AsTime().UTC()
			}
			return domain.DecideWaiveFine(s, domain.WaiveFine{
				FineID:   cmd.GetFineId(),
				Reason:   cmd.GetReason(),
				WaivedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, waiveH)
}
