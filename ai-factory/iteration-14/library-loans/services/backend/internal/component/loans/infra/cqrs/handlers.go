package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	loansdb "github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/loans/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// ClassifyError maps expected loans domain refusals to command.Reject.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidLoanDetails):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrInvalidRequest, err.Error()))
	case errors.Is(err, domain.ErrLoanNotFound):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrNotFound, err.Error()))
	case errors.Is(err, domain.ErrPatronNotEligible),
		errors.Is(err, domain.ErrCopyNotAvailable),
		errors.Is(err, domain.ErrPatronLoanLimitExceeded),
		errors.Is(err, domain.ErrCopyAlreadyCheckedOut),
		errors.Is(err, domain.ErrLoanAlreadyReturned):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrConflict, err.Error()))
	default:
		return nil
	}
}

// RegisterCommandHandlers binds public and internal policy commands onto bus.
func RegisterCommandHandlers(
	bus *command.Bus,
	checkoutAdapter persistence.Adapter[loansdb.LoanTxState, any],
	loanAdapter persistence.Adapter[domain.Loan, any],
	patronAdapter persistence.Adapter[domain.PatronEligibility, any],
	copyAdapter persistence.Adapter[domain.CopyAvailability, any],
) error {
	innerCheckout, err := persistence.NewCommandHandler(
		checkoutAdapter,
		func(cmd *cmdv1.CheckoutCopy) string { return cmd.GetLoanId() },
		func(s loansdb.LoanTxState, cmd *cmdv1.CheckoutCopy) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetLoanId()); parseErr != nil {
				return nil, domain.ErrInvalidLoanDetails
			}
			if _, parseErr := uuid.Parse(cmd.GetPatronId()); parseErr != nil {
				return nil, domain.ErrInvalidLoanDetails
			}
			if _, parseErr := uuid.Parse(cmd.GetCopyId()); parseErr != nil {
				return nil, domain.ErrInvalidLoanDetails
			}
			ts := protohelp.TimeFromProto(cmd.GetCheckedOutAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideCheckoutCopy(s.Loan, domain.CheckoutCopy{
				LoanID:          cmd.GetLoanId(),
				PatronID:        cmd.GetPatronId(),
				CopyID:          cmd.GetCopyId(),
				CheckedOutAt:    ts,
				PatronStatus:    s.PatronStatus,
				CopyStatus:      s.CopyStatus,
				ActiveLoanCount: s.ActiveLoanCount,
			})
		},
	)
	if err != nil {
		return err
	}
	checkoutWrapper := cqrsbus.CmdFunc[*cmdv1.CheckoutCopy](func(ctx context.Context, cmd *cmdv1.CheckoutCopy) error {
		scopedCtx := loansdb.WithCheckoutScope(ctx, loansdb.CheckoutScope{
			PatronID: cmd.GetPatronId(),
			CopyID:   cmd.GetCopyId(),
		})
		return innerCheckout.Handle(scopedCtx, cmd)
	})
	if err := command.Register(bus, checkoutWrapper); err != nil {
		return err
	}

	returnH, err := persistence.NewCommandHandler(
		loanAdapter,
		func(cmd *cmdv1.ReturnCopy) string { return cmd.GetLoanId() },
		func(s domain.Loan, cmd *cmdv1.ReturnCopy) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetLoanId()); parseErr != nil {
				return nil, domain.ErrInvalidLoanDetails
			}
			ts := protohelp.TimeFromProto(cmd.GetReturnedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideReturnCopy(s, domain.ReturnCopy{
				LoanID:     cmd.GetLoanId(),
				Damaged:    cmd.GetDamaged(),
				ReturnedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, returnH); err != nil {
		return err
	}

	syncPatronH, err := persistence.NewCommandHandler(
		patronAdapter,
		func(cmd domain.SyncPatronEligibility) string { return cmd.PatronID },
		domain.DecideSyncPatronEligibility,
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, syncPatronH); err != nil {
		return err
	}

	syncCopyH, err := persistence.NewCommandHandler(
		copyAdapter,
		func(cmd domain.SyncCopyAvailability) string { return cmd.CopyID },
		domain.DecideSyncCopyAvailability,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, syncCopyH)
}

// RegisterQueryHandlers binds all public loans queries onto bus.
func RegisterQueryHandlers(bus *query.Bus, qs *loansdb.QueryStore) error {
	if err := query.Register(bus, cqrsbus.QryFunc[*qryv1.GetLoan, *qryv1.LoanView](func(ctx context.Context, q *qryv1.GetLoan) (*qryv1.LoanView, error) {
		if _, err := uuid.Parse(q.GetLoanId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		row, err := qs.GetLoan(ctx, q.GetLoanId())
		if errors.Is(err, loansdb.ErrNotFound) {
			return nil, public.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return toProtoLoan(row), nil
	})); err != nil {
		return err
	}

	return query.Register(bus, cqrsbus.QryFunc[*qryv1.ListPatronLoans, *qryv1.ListPatronLoansResponse](func(ctx context.Context, q *qryv1.ListPatronLoans) (*qryv1.ListPatronLoansResponse, error) {
		if _, err := uuid.Parse(q.GetPatronId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		rows, total, err := qs.ListPatronLoans(ctx, q.GetPatronId(), q.Status, int(q.GetLimit()), int(q.GetOffset()))
		if err != nil {
			return nil, err
		}
		out := make([]*qryv1.LoanView, 0, len(rows))
		for _, r := range rows {
			out = append(out, toProtoLoan(r))
		}
		return &qryv1.ListPatronLoansResponse{
			Loans: out,
			Total: protohelp.ClampInt32(total),
		}, nil
	}))
}

func toProtoLoan(r loansdb.LoanRow) *qryv1.LoanView {
	return &qryv1.LoanView{
		LoanId:       r.LoanID,
		PatronId:     r.PatronID,
		CopyId:       r.CopyID,
		Status:       r.Status,
		CheckedOutAt: protohelp.ProtoFromTime(r.CheckedOutAt),
		DueAt:        protohelp.ProtoFromTime(r.DueAt),
		ReturnedAt:   protohelp.ProtoFromTimePtr(r.ReturnedAt),
		OverdueDays:  r.OverdueDays,
		Damaged:      r.Damaged,
		Version:      r.Version,
	}
}
