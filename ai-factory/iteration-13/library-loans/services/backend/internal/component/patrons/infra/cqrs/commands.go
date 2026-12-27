package cqrs

import (
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	pubcmds "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
)

// RegisterCommands registers all patrons command handlers onto bus.
func RegisterCommands(bus *command.Bus, adapter persistence.Adapter[domain.Patron, any]) error {
	registerH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.RegisterPatron) string {
			if cmd.GetPatronId() == "" {
				return uuid.NewString()
			}
			return cmd.GetPatronId()
		},
		func(s domain.Patron, cmd *pubcmds.RegisterPatron) ([]any, error) {
			id := s.PatronID
			if id == "" {
				id = cmd.GetPatronId()
			}
			regAt := time.Now().UTC()
			if cmd.GetRegisteredAt() != nil {
				regAt = cmd.GetRegisteredAt().AsTime().UTC()
			}
			return domain.DecideRegisterPatron(s, domain.RegisterPatron{
				PatronID:         id,
				MembershipNumber: cmd.GetMembershipNumber(),
				FullName:         cmd.GetFullName(),
				Email:            cmd.GetEmail(),
				Phone:            cmd.GetPhone(),
				Address:          cmd.GetAddress(),
				RegisteredAt:     regAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, registerH); err != nil {
		return err
	}

	updateH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.UpdatePatronContact) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *pubcmds.UpdatePatronContact) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetUpdatedAt() != nil {
				at = cmd.GetUpdatedAt().AsTime().UTC()
			}
			return domain.DecideUpdatePatronContact(s, domain.UpdatePatronContact{
				PatronID:  cmd.GetPatronId(),
				Email:     cmd.GetEmail(),
				Phone:     cmd.GetPhone(),
				Address:   cmd.GetAddress(),
				UpdatedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, updateH); err != nil {
		return err
	}

	suspendH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.SuspendPatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *pubcmds.SuspendPatron) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetSuspendedAt() != nil {
				at = cmd.GetSuspendedAt().AsTime().UTC()
			}
			return domain.DecideSuspendPatron(s, domain.SuspendPatron{
				PatronID:    cmd.GetPatronId(),
				Reason:      cmd.GetReason(),
				SuspendedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, suspendH); err != nil {
		return err
	}

	reinstateH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.ReinstatePatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *pubcmds.ReinstatePatron) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetReinstatedAt() != nil {
				at = cmd.GetReinstatedAt().AsTime().UTC()
			}
			return domain.DecideReinstatePatron(s, domain.ReinstatePatron{
				PatronID:     cmd.GetPatronId(),
				ReinstatedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, reinstateH); err != nil {
		return err
	}

	eraseH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *pubcmds.ErasePatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *pubcmds.ErasePatron) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetErasedAt() != nil {
				at = cmd.GetErasedAt().AsTime().UTC()
			}
			return domain.DecideErasePatron(s, domain.ErasePatron{
				PatronID: cmd.GetPatronId(),
				ErasedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, eraseH)
}
