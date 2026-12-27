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

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finesdb "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/fines/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// ClassifyError maps expected fines domain refusals to command.Reject.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidLateFee):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrInvalidRequest, err.Error()))
	case errors.Is(err, domain.ErrFineNotFound):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrNotFound, err.Error()))
	case errors.Is(err, domain.ErrFineNotOpen):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrConflict, err.Error()))
	default:
		return nil
	}
}

// RegisterCommandHandlers binds public and internal policy commands onto bus.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Fine, any]) error {
	payH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.PayFine) string { return cmd.GetFineId() },
		func(s domain.Fine, cmd *cmdv1.PayFine) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetFineId()); parseErr != nil {
				return nil, domain.ErrInvalidLateFee
			}
			ts := protohelp.TimeFromProto(cmd.GetPaidAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecidePayFine(s, domain.PayFine{
				FineID: cmd.GetFineId(),
				PaidAt: ts,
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
		func(cmd *cmdv1.WaiveFine) string { return cmd.GetFineId() },
		func(s domain.Fine, cmd *cmdv1.WaiveFine) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetFineId()); parseErr != nil {
				return nil, domain.ErrInvalidLateFee
			}
			ts := protohelp.TimeFromProto(cmd.GetWaivedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideWaiveFine(s, domain.WaiveFine{
				FineID:   cmd.GetFineId(),
				Reason:   cmd.GetReason(),
				WaivedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, waiveH); err != nil {
		return err
	}

	// Internal policy-only command
	assessH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.AssessLateFee) string { return cmd.FineID },
		domain.DecideAssessLateFee,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, assessH)
}

// RegisterQueryHandlers binds all public fines queries onto bus.
func RegisterQueryHandlers(bus *query.Bus, qs *finesdb.QueryStore) error {
	if err := query.Register(bus, cqrsbus.QryFunc[*qryv1.GetFine, *qryv1.FineView](func(ctx context.Context, q *qryv1.GetFine) (*qryv1.FineView, error) {
		if _, err := uuid.Parse(q.GetFineId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		row, err := qs.GetFine(ctx, q.GetFineId())
		if errors.Is(err, finesdb.ErrNotFound) {
			return nil, public.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return toProtoFine(row), nil
	})); err != nil {
		return err
	}

	return query.Register(bus, cqrsbus.QryFunc[*qryv1.ListPatronFines, *qryv1.ListPatronFinesResponse](func(ctx context.Context, q *qryv1.ListPatronFines) (*qryv1.ListPatronFinesResponse, error) {
		if _, err := uuid.Parse(q.GetPatronId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		rows, total, err := qs.ListPatronFines(ctx, q.GetPatronId(), q.Status, int(q.GetLimit()), int(q.GetOffset()))
		if err != nil {
			return nil, err
		}
		out := make([]*qryv1.FineView, 0, len(rows))
		for _, r := range rows {
			out = append(out, toProtoFine(r))
		}
		return &qryv1.ListPatronFinesResponse{
			Fines: out,
			Total: protohelp.ClampInt32(total),
		}, nil
	}))
}

func toProtoFine(r finesdb.FineRow) *qryv1.FineView {
	return &qryv1.FineView{
		FineId:      r.FineID,
		LoanId:      r.LoanID,
		PatronId:    r.PatronID,
		CopyId:      r.CopyID,
		OverdueDays: r.OverdueDays,
		AmountCents: r.AmountCents,
		Currency:    r.Currency,
		Status:      r.Status,
		WaiveReason: r.WaiveReason,
		AssessedAt:  protohelp.ProtoFromTime(r.AssessedAt),
		SettledAt:   protohelp.ProtoFromTimePtr(r.SettledAt),
		Version:     r.Version,
	}
}
