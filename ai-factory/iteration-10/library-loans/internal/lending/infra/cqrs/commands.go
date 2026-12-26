package lendingcqrs

import (
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"library-loans/internal/lending/domain"
	lendingpg "library-loans/internal/lending/infra/persistence"
	"library-loans/internal/lending/public/commands"
)

type Repos struct {
	Patrons      *lendingpg.PatronRepository
	Copies       *lendingpg.CopyRepository
	Loans        *lendingpg.LoanRepository
	LateFees     *lendingpg.LateFeeRepository
	AuditEntries *lendingpg.AuditEntryRepository
}

// RegisterCommands registers public command contracts (from delivery edges) and
// internal domain commands (from async policy subscribers) onto bus.
func RegisterCommands(bus *command.Bus, repos Repos) error {
	patronAdapter := repos.Patrons.Adapter()
	copyAdapter := repos.Copies.Adapter()
	loanAdapter := repos.Loans.Adapter()
	feeAdapter := repos.LateFees.Adapter()
	auditAdapter := repos.AuditEntries.Adapter()

	if err := bind(bus, patronAdapter, func(c commands.RegisterPatronV1) string { return c.PatronID }, func(s domain.PatronState, c commands.RegisterPatronV1) ([]any, error) {
		at := c.RegisteredAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideRegisterPatron(s, domain.RegisterPatron{
			PatronID:     c.PatronID,
			FullName:     c.FullName,
			Email:        c.Email,
			Phone:        c.Phone,
			RegisteredAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, patronAdapter, func(c commands.UpdatePatronContactV1) string { return c.PatronID }, func(s domain.PatronState, c commands.UpdatePatronContactV1) ([]any, error) {
		at := c.UpdatedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideUpdatePatronContact(s, domain.UpdatePatronContact{
			PatronID:  c.PatronID,
			Email:     c.Email,
			Phone:     c.Phone,
			UpdatedAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, patronAdapter, func(c commands.ErasePatronV1) string { return c.PatronID }, func(s domain.PatronState, c commands.ErasePatronV1) ([]any, error) {
		at := c.ErasedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideErasePatron(s, domain.ErasePatron{
			PatronID: c.PatronID,
			ErasedAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, patronAdapter, func(c commands.LiftPatronSuspensionV1) string { return c.PatronID }, func(s domain.PatronState, c commands.LiftPatronSuspensionV1) ([]any, error) {
		at := c.LiftedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideLiftPatronSuspension(s, domain.LiftPatronSuspension{
			PatronID: c.PatronID,
			LiftedAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, copyAdapter, func(c commands.RegisterCopyV1) string { return c.CopyID }, func(s domain.CopyState, c commands.RegisterCopyV1) ([]any, error) {
		at := c.RegisteredAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideRegisterCopy(s, domain.RegisterCopy{
			CopyID:       c.CopyID,
			ISBN:         c.ISBN,
			Title:        c.Title,
			Author:       c.Author,
			RegisteredAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, loanAdapter, func(c commands.OpenLoanV1) string { return c.LoanID }, func(s domain.LoanState, c commands.OpenLoanV1) ([]any, error) {
		at := c.BorrowedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideOpenLoan(s, domain.OpenLoan{
			LoanID:     c.LoanID,
			CopyID:     c.CopyID,
			PatronID:   c.PatronID,
			BorrowedAt: at,
			DueAt:      c.DueAt,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, loanAdapter, func(c commands.ReturnLoanV1) string { return c.LoanID }, func(s domain.LoanState, c commands.ReturnLoanV1) ([]any, error) {
		at := c.ReturnedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecideReturnLoan(s, domain.ReturnLoan{
			LoanID:     c.LoanID,
			Condition:  c.Condition,
			ReturnedAt: at,
		})
	}); err != nil {
		return err
	}

	if err := bind(bus, feeAdapter, func(c commands.PayLateFeeV1) string { return c.LateFeeID }, func(s domain.LateFeeState, c commands.PayLateFeeV1) ([]any, error) {
		at := c.PaidAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		return domain.DecidePayLateFee(s, domain.PayLateFee{
			LateFeeID: c.LateFeeID,
			PaidAt:    at,
		})
	}); err != nil {
		return err
	}

	// Internal policy-triggered domain commands.
	if err := bind(bus, patronAdapter, func(c domain.SuspendPatron) string { return c.PatronID }, domain.DecideSuspendPatron); err != nil {
		return err
	}
	if err := bind(bus, copyAdapter, func(c domain.MarkCopyBorrowed) string { return c.CopyID }, domain.DecideMarkCopyBorrowed); err != nil {
		return err
	}
	if err := bind(bus, copyAdapter, func(c domain.RestockCopy) string { return c.CopyID }, domain.DecideRestockCopy); err != nil {
		return err
	}
	if err := bind(bus, copyAdapter, func(c domain.QuarantineCopy) string { return c.CopyID }, domain.DecideQuarantineCopy); err != nil {
		return err
	}
	if err := bind(bus, feeAdapter, func(c domain.AssessLateFee) string { return c.LateFeeID }, domain.DecideAssessLateFee); err != nil {
		return err
	}
	if err := bind(bus, auditAdapter, func(c domain.RecordAuditEntry) string { return c.AuditID }, domain.DecideRecordAuditEntry); err != nil {
		return err
	}
	return nil
}

func bind[S any, E any, C any](bus *command.Bus, adapter persistence.Adapter[S, E], idOf func(C) string, decide func(S, C) ([]E, error)) error {
	h, err := persistence.NewCommandHandler(adapter, idOf, decide)
	if err != nil {
		return fmt.Errorf("create command handler: %w", err)
	}
	return command.Register(bus, h)
}
