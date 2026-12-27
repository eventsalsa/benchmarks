package cqrs

import (
	"context"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	pubcmds "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

// StandingSyncApplier executes PatronStanding sync commands with producer source_version.
type StandingSyncApplier interface {
	ApplySync(ctx context.Context, id string, incomingVersion int64, decide func(domain.PatronStanding) ([]any, error)) ([]any, error)
}

// AvailabilitySyncApplier executes CopyAvailability sync commands with producer source_version.
type AvailabilitySyncApplier interface {
	ApplySync(ctx context.Context, id string, incomingVersion int64, decide func(domain.CopyAvailability) ([]any, error)) ([]any, error)
}

// SyncAppliers optionally supplies version-aware stores for PatronStanding and CopyAvailability.
type SyncAppliers struct {
	Standings    StandingSyncApplier
	Availability AvailabilitySyncApplier
}

// RegisterCommands registers lending public and internal policy command handlers onto bus.
func RegisterCommands(
	bus *command.Bus,
	loanAdapter persistence.Adapter[domain.Loan, any],
	standingAdapter persistence.Adapter[domain.PatronStanding, any],
	availAdapter persistence.Adapter[domain.CopyAvailability, any],
	syncOpt ...SyncAppliers,
) error {
	checkoutH, err := persistence.NewCommandHandler(
		loanAdapter,
		func(cmd *pubcmds.CheckoutCopy) string {
			if cmd.GetLoanId() == "" {
				return uuid.NewString()
			}
			return cmd.GetLoanId()
		},
		func(s domain.Loan, cmd *pubcmds.CheckoutCopy) ([]any, error) {
			id := s.LoanID
			if id == "" {
				id = cmd.GetLoanId()
			}
			checkedAt := time.Now().UTC()
			if cmd.GetCheckedOutAt() != nil {
				checkedAt = cmd.GetCheckedOutAt().AsTime().UTC()
			}
			var dueAt time.Time
			if cmd.GetDueAt() != nil {
				dueAt = cmd.GetDueAt().AsTime().UTC()
			}
			return domain.DecideCheckoutCopy(s, domain.CheckoutCopy{
				LoanID:       id,
				PatronID:     cmd.GetPatronId(),
				CopyID:       cmd.GetCopyId(),
				CheckedOutAt: checkedAt,
				DueAt:        dueAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, checkoutH); err != nil {
		return err
	}

	returnH, err := persistence.NewCommandHandler(
		loanAdapter,
		func(cmd *pubcmds.ReturnCopy) string { return cmd.GetLoanId() },
		func(s domain.Loan, cmd *pubcmds.ReturnCopy) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetReturnedAt() != nil {
				at = cmd.GetReturnedAt().AsTime().UTC()
			}
			return domain.DecideReturnCopy(s, domain.ReturnCopy{
				LoanID:     cmd.GetLoanId(),
				Condition:  cmd.GetCondition(),
				Notes:      cmd.GetNotes(),
				ReturnedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, returnH); err != nil {
		return err
	}

	// Internal policy-only commands for PatronStanding & CopyAvailability.
	var sync SyncAppliers
	if len(syncOpt) > 0 {
		sync = syncOpt[0]
	}

	if sync.Standings != nil {
		if err := command.Register(bus, command.Func[domain.RegisterPatronStanding](func(ctx context.Context, c domain.RegisterPatronStanding) error {
			_, err := sync.Standings.ApplySync(ctx, c.PatronID, c.SourceVersion, func(s domain.PatronStanding) ([]any, error) {
				return domain.DecideRegisterPatronStanding(s, c)
			})
			return err
		})); err != nil {
			return err
		}
		if err := command.Register(bus, command.Func[domain.SuspendPatronStanding](func(ctx context.Context, c domain.SuspendPatronStanding) error {
			_, err := sync.Standings.ApplySync(ctx, c.PatronID, c.SourceVersion, func(s domain.PatronStanding) ([]any, error) {
				return domain.DecideSuspendPatronStanding(s, c)
			})
			return err
		})); err != nil {
			return err
		}
		if err := command.Register(bus, command.Func[domain.ReinstatePatronStanding](func(ctx context.Context, c domain.ReinstatePatronStanding) error {
			_, err := sync.Standings.ApplySync(ctx, c.PatronID, c.SourceVersion, func(s domain.PatronStanding) ([]any, error) {
				return domain.DecideReinstatePatronStanding(s, c)
			})
			return err
		})); err != nil {
			return err
		}
		if err := command.Register(bus, command.Func[domain.ClosePatronStanding](func(ctx context.Context, c domain.ClosePatronStanding) error {
			_, err := sync.Standings.ApplySync(ctx, c.PatronID, c.SourceVersion, func(s domain.PatronStanding) ([]any, error) {
				return domain.DecideClosePatronStanding(s, c)
			})
			return err
		})); err != nil {
			return err
		}
	} else {
		regStandingH, err := persistence.NewCommandHandler(standingAdapter, func(c domain.RegisterPatronStanding) string { return c.PatronID }, domain.DecideRegisterPatronStanding)
		if err != nil {
			return err
		}
		if err := command.Register(bus, regStandingH); err != nil {
			return err
		}
		suspStandingH, err := persistence.NewCommandHandler(standingAdapter, func(c domain.SuspendPatronStanding) string { return c.PatronID }, domain.DecideSuspendPatronStanding)
		if err != nil {
			return err
		}
		if err := command.Register(bus, suspStandingH); err != nil {
			return err
		}
		reinStandingH, err := persistence.NewCommandHandler(standingAdapter, func(c domain.ReinstatePatronStanding) string { return c.PatronID }, domain.DecideReinstatePatronStanding)
		if err != nil {
			return err
		}
		if err := command.Register(bus, reinStandingH); err != nil {
			return err
		}
		closeStandingH, err := persistence.NewCommandHandler(standingAdapter, func(c domain.ClosePatronStanding) string { return c.PatronID }, domain.DecideClosePatronStanding)
		if err != nil {
			return err
		}
		if err := command.Register(bus, closeStandingH); err != nil {
			return err
		}
	}

	if sync.Availability != nil {
		if err := command.Register(bus, command.Func[domain.RegisterAvailableCopy](func(ctx context.Context, c domain.RegisterAvailableCopy) error {
			_, err := sync.Availability.ApplySync(ctx, c.CopyID, c.SourceVersion, func(s domain.CopyAvailability) ([]any, error) {
				return domain.DecideRegisterAvailableCopy(s, c)
			})
			return err
		})); err != nil {
			return err
		}
		if err := command.Register(bus, command.Func[domain.MarkCopyAvailable](func(ctx context.Context, c domain.MarkCopyAvailable) error {
			_, err := sync.Availability.ApplySync(ctx, c.CopyID, c.SourceVersion, func(s domain.CopyAvailability) ([]any, error) {
				return domain.DecideMarkCopyAvailable(s, c)
			})
			return err
		})); err != nil {
			return err
		}
		return command.Register(bus, command.Func[domain.MarkCopyUnavailable](func(ctx context.Context, c domain.MarkCopyUnavailable) error {
			_, err := sync.Availability.ApplySync(ctx, c.CopyID, c.SourceVersion, func(s domain.CopyAvailability) ([]any, error) {
				return domain.DecideMarkCopyUnavailable(s, c)
			})
			return err
		}))
	}

	regCopyH, err := persistence.NewCommandHandler(availAdapter, func(c domain.RegisterAvailableCopy) string { return c.CopyID }, domain.DecideRegisterAvailableCopy)
	if err != nil {
		return err
	}
	if err := command.Register(bus, regCopyH); err != nil {
		return err
	}
	markAvailH, err := persistence.NewCommandHandler(availAdapter, func(c domain.MarkCopyAvailable) string { return c.CopyID }, domain.DecideMarkCopyAvailable)
	if err != nil {
		return err
	}
	if err := command.Register(bus, markAvailH); err != nil {
		return err
	}
	markUnavailH, err := persistence.NewCommandHandler(availAdapter, func(c domain.MarkCopyUnavailable) string { return c.CopyID }, domain.DecideMarkCopyUnavailable)
	if err != nil {
		return err
	}
	return command.Register(bus, markUnavailH)
}
