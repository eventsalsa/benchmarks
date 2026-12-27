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

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catalogdb "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// ClassifyError maps expected catalog domain refusals to command.Reject.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidCopyDetails):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrInvalidRequest, err.Error()))
	case errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrNotFound, err.Error()))
	case errors.Is(err, domain.ErrCopyNotAvailable),
		errors.Is(err, domain.ErrCopyAlreadyExists),
		errors.Is(err, domain.ErrCopyRetired),
		errors.Is(err, domain.ErrCopyNotQuarantined),
		errors.Is(err, domain.ErrCopyCheckedOut),
		errors.Is(err, domain.ErrCopyAlreadyRetired):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrConflict, err.Error()))
	default:
		return nil
	}
}

// RegisterCommandHandlers binds public and internal policy commands onto bus.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Copy, any]) error {
	regH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.RegisterCopy) string { return cmd.GetCopyId() },
		func(s domain.Copy, cmd *cmdv1.RegisterCopy) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetCopyId()); parseErr != nil {
				return nil, domain.ErrInvalidCopyDetails
			}
			ts := protohelp.TimeFromProto(cmd.GetRegisteredAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideRegisterCopy(s, domain.RegisterCopy{
				CopyID:       cmd.GetCopyId(),
				ISBN:         cmd.GetIsbn(),
				Title:        cmd.GetTitle(),
				Author:       cmd.GetAuthor(),
				Branch:       cmd.GetBranch(),
				RegisteredAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, regH); err != nil {
		return err
	}

	relH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.ReleaseCopyFromQuarantine) string { return cmd.GetCopyId() },
		func(s domain.Copy, cmd *cmdv1.ReleaseCopyFromQuarantine) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetOccurredAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideReleaseCopyFromQuarantine(s, domain.ReleaseCopyFromQuarantine{
				CopyID:     cmd.GetCopyId(),
				OccurredAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, relH); err != nil {
		return err
	}

	retireH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.RetireCopy) string { return cmd.GetCopyId() },
		func(s domain.Copy, cmd *cmdv1.RetireCopy) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetOccurredAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideRetireCopy(s, domain.RetireCopy{
				CopyID:     cmd.GetCopyId(),
				Reason:     cmd.GetReason(),
				OccurredAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, retireH); err != nil {
		return err
	}

	// Internal policy-only commands
	markOutH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.MarkCopyCheckedOut) string { return cmd.CopyID },
		domain.DecideMarkCopyCheckedOut,
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, markOutH); err != nil {
		return err
	}

	restockH, err := persistence.NewCommandHandler(
		adapter,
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
		adapter,
		func(cmd domain.QuarantineCopy) string { return cmd.CopyID },
		domain.DecideQuarantineCopy,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, quarantineH)
}

// RegisterQueryHandlers binds all public catalog queries onto bus.
func RegisterQueryHandlers(bus *query.Bus, qs *catalogdb.QueryStore) error {
	if err := query.Register(bus, cqrsbus.QryFunc[*qryv1.GetCopy, *qryv1.CopyView](func(ctx context.Context, q *qryv1.GetCopy) (*qryv1.CopyView, error) {
		if _, err := uuid.Parse(q.GetCopyId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		row, err := qs.GetCopy(ctx, q.GetCopyId())
		if errors.Is(err, catalogdb.ErrNotFound) {
			return nil, public.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return toProtoCopy(row), nil
	})); err != nil {
		return err
	}

	return query.Register(bus, cqrsbus.QryFunc[*qryv1.ListCopies, *qryv1.ListCopiesResponse](func(ctx context.Context, q *qryv1.ListCopies) (*qryv1.ListCopiesResponse, error) {
		rows, total, err := qs.ListCopies(ctx, catalogdb.CopyFilter{
			Status: q.Status,
			ISBN:   q.Isbn,
			Branch: q.Branch,
			Limit:  int(q.GetLimit()),
			Offset: int(q.GetOffset()),
		})
		if err != nil {
			return nil, err
		}
		out := make([]*qryv1.CopyView, 0, len(rows))
		for _, r := range rows {
			out = append(out, toProtoCopy(r))
		}
		return &qryv1.ListCopiesResponse{
			Copies: out,
			Total:  protohelp.ClampInt32(total),
		}, nil
	}))
}

func toProtoCopy(r catalogdb.CopyRow) *qryv1.CopyView {
	return &qryv1.CopyView{
		CopyId:        r.CopyID,
		Isbn:          r.ISBN,
		Title:         r.Title,
		Author:        r.Author,
		Branch:        r.Branch,
		Status:        r.Status,
		CurrentLoanId: r.CurrentLoanID,
		Reason:        r.Reason,
		RegisteredAt:  protohelp.ProtoFromTime(r.RegisteredAt),
		UpdatedAt:     protohelp.ProtoFromTime(r.UpdatedAt),
		Version:       r.Version,
	}
}
