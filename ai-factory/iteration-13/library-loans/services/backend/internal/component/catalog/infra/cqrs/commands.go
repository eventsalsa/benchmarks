package cqrs

import (
	"context"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	pubcmds "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
)

// LoanFencedCopyApplier executes loan-driven Copy transitions with per-loan out-of-order fencing.
type LoanFencedCopyApplier interface {
	ApplyLoanTransition(
		ctx context.Context,
		copyID, loanID, fenceState string,
		at time.Time,
		decide func(state domain.Copy, priorLoanState string) ([]any, error),
	) ([]any, error)
}

// RegisterCommands registers both public and internal policy command handlers for catalog.
func RegisterCommands(
	bus *command.Bus,
	bookAdapter persistence.Adapter[domain.Book, any],
	copyAdapter persistence.Adapter[domain.Copy, any],
	loanFence ...LoanFencedCopyApplier,
) error {
	addBookH, err := persistence.NewCommandHandler(
		bookAdapter,
		func(cmd *pubcmds.AddBook) string {
			if cmd.GetBookId() == "" {
				return uuid.NewString()
			}
			return cmd.GetBookId()
		},
		func(s domain.Book, cmd *pubcmds.AddBook) ([]any, error) {
			id := s.BookID
			if id == "" {
				id = cmd.GetBookId()
			}
			at := time.Now().UTC()
			if cmd.GetAddedAt() != nil {
				at = cmd.GetAddedAt().AsTime().UTC()
			}
			return domain.DecideAddBook(s, domain.AddBook{
				BookID:        id,
				ISBN:          cmd.GetIsbn(),
				Title:         cmd.GetTitle(),
				Author:        cmd.GetAuthor(),
				PublishedYear: cmd.GetPublishedYear(),
				AddedAt:       at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, addBookH); err != nil {
		return err
	}

	updateBookH, err := persistence.NewCommandHandler(
		bookAdapter,
		func(cmd *pubcmds.UpdateBook) string { return cmd.GetBookId() },
		func(s domain.Book, cmd *pubcmds.UpdateBook) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetUpdatedAt() != nil {
				at = cmd.GetUpdatedAt().AsTime().UTC()
			}
			return domain.DecideUpdateBook(s, domain.UpdateBook{
				BookID:        cmd.GetBookId(),
				Title:         cmd.GetTitle(),
				Author:        cmd.GetAuthor(),
				PublishedYear: cmd.GetPublishedYear(),
				UpdatedAt:     at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, updateBookH); err != nil {
		return err
	}

	addCopyH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd *pubcmds.AddCopy) string {
			if cmd.GetCopyId() == "" {
				return uuid.NewString()
			}
			return cmd.GetCopyId()
		},
		func(s domain.Copy, cmd *pubcmds.AddCopy) ([]any, error) {
			id := s.CopyID
			if id == "" {
				id = cmd.GetCopyId()
			}
			at := time.Now().UTC()
			if cmd.GetAddedAt() != nil {
				at = cmd.GetAddedAt().AsTime().UTC()
			}
			return domain.DecideAddCopy(s, domain.AddCopy{
				CopyID:  id,
				BookID:  cmd.GetBookId(),
				Barcode: cmd.GetBarcode(),
				AddedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, addCopyH); err != nil {
		return err
	}

	releaseH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd *pubcmds.ReleaseQuarantine) string { return cmd.GetCopyId() },
		func(s domain.Copy, cmd *pubcmds.ReleaseQuarantine) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetReleasedAt() != nil {
				at = cmd.GetReleasedAt().AsTime().UTC()
			}
			return domain.DecideReleaseQuarantine(s, domain.ReleaseQuarantine{
				CopyID:     cmd.GetCopyId(),
				ReleasedAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, releaseH); err != nil {
		return err
	}

	retireH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd *pubcmds.RetireCopy) string { return cmd.GetCopyId() },
		func(s domain.Copy, cmd *pubcmds.RetireCopy) ([]any, error) {
			at := time.Now().UTC()
			if cmd.GetRetiredAt() != nil {
				at = cmd.GetRetiredAt().AsTime().UTC()
			}
			return domain.DecideRetireCopy(s, domain.RetireCopy{
				CopyID:    cmd.GetCopyId(),
				Reason:    cmd.GetReason(),
				RetiredAt: at,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, retireH); err != nil {
		return err
	}

	// Internal policy-only commands (kept out of public/commands/).
	var applier LoanFencedCopyApplier
	if len(loanFence) > 0 && loanFence[0] != nil {
		applier = loanFence[0]
	}

	if applier != nil {
		if err := command.Register(bus, command.Func[domain.MarkCopyCheckedOut](func(ctx context.Context, cmd domain.MarkCopyCheckedOut) error {
			_, err := applier.ApplyLoanTransition(ctx, cmd.CopyID, cmd.LoanID, domain.LoanFenceCheckedOut, cmd.CheckedAt,
				func(s domain.Copy, prior string) ([]any, error) {
					cmd.PriorLoanState = prior
					return domain.DecideMarkCopyCheckedOut(s, cmd)
				})
			return err
		})); err != nil {
			return err
		}
		if err := command.Register(bus, command.Func[domain.RestockCopy](func(ctx context.Context, cmd domain.RestockCopy) error {
			_, err := applier.ApplyLoanTransition(ctx, cmd.CopyID, cmd.LoanID, domain.LoanFenceReturned, cmd.RestockedAt,
				func(s domain.Copy, prior string) ([]any, error) {
					cmd.PriorLoanState = prior
					return domain.DecideRestockCopy(s, cmd)
				})
			return err
		})); err != nil {
			return err
		}
		return command.Register(bus, command.Func[domain.QuarantineCopy](func(ctx context.Context, cmd domain.QuarantineCopy) error {
			_, err := applier.ApplyLoanTransition(ctx, cmd.CopyID, cmd.LoanID, domain.LoanFenceReturned, cmd.QuarantinedAt,
				func(s domain.Copy, prior string) ([]any, error) {
					cmd.PriorLoanState = prior
					return domain.DecideQuarantineCopy(s, cmd)
				})
			return err
		}))
	}

	markCheckedOutH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd domain.MarkCopyCheckedOut) string { return cmd.CopyID },
		domain.DecideMarkCopyCheckedOut,
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, markCheckedOutH); err != nil {
		return err
	}

	restockH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd domain.RestockCopy) string { return cmd.CopyID },
		domain.DecideRestockCopy,
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, restockH); err != nil {
		return err
	}

	quarantineH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd domain.QuarantineCopy) string { return cmd.CopyID },
		domain.DecideQuarantineCopy,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, quarantineH)
}
