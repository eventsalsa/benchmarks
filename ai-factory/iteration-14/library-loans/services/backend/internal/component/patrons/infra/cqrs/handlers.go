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

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patronsdb "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// ClassifyError maps expected patron domain refusals to command.Reject wrapping compact public sentinels.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatronDetails),
		errors.Is(err, domain.ErrInvalidContactDetails),
		errors.Is(err, domain.ErrInvalidOverrideReason):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrInvalidRequest, err.Error()))
	case errors.Is(err, domain.ErrPatronNotFound):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrNotFound, err.Error()))
	case errors.Is(err, domain.ErrDuplicatePatronEmail),
		errors.Is(err, domain.ErrPatronAlreadyExists),
		errors.Is(err, domain.ErrPatronSuspended),
		errors.Is(err, domain.ErrPatronErased),
		errors.Is(err, domain.ErrPatronAlreadySuspended),
		errors.Is(err, domain.ErrPatronNotSuspended):
		return command.Reject(fmt.Errorf("%w: %s", public.ErrConflict, err.Error()))
	default:
		return nil
	}
}

// RegisterCommandHandlers binds all public patrons commands onto bus.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Patron, any]) error {
	registerHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.RegisterPatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.RegisterPatron) ([]any, error) {
			if _, parseErr := uuid.Parse(cmd.GetPatronId()); parseErr != nil {
				return nil, domain.ErrInvalidPatronDetails
			}
			ts := protohelp.TimeFromProto(cmd.GetRegisteredAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideRegisterPatron(s, domain.RegisterPatron{
				PatronID:     cmd.GetPatronId(),
				FullName:     cmd.GetFullName(),
				Email:        cmd.GetEmail(),
				Phone:        cmd.Phone,
				Address:      cmd.Address,
				RegisteredAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, registerHandler); err != nil {
		return err
	}

	updateHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.UpdatePatronContact) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.UpdatePatronContact) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetUpdatedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideUpdatePatronContact(s, domain.UpdatePatronContact{
				PatronID:  cmd.GetPatronId(),
				FullName:  cmd.GetFullName(),
				Email:     cmd.GetEmail(),
				Phone:     cmd.Phone,
				Address:   cmd.Address,
				UpdatedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, updateHandler); err != nil {
		return err
	}

	suspendHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.SuspendPatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.SuspendPatron) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetSuspendedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideSuspendPatron(s, domain.SuspendPatron{
				PatronID:    cmd.GetPatronId(),
				Reason:      cmd.GetReason(),
				SuspendedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, suspendHandler); err != nil {
		return err
	}

	reinstateHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.ReinstatePatron) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.ReinstatePatron) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetReinstatedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideReinstatePatron(s, domain.ReinstatePatron{
				PatronID:     cmd.GetPatronId(),
				ReinstatedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, reinstateHandler); err != nil {
		return err
	}

	overrideHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.OverrideSuspension) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.OverrideSuspension) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetOverriddenAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideOverrideSuspension(s, domain.OverrideSuspension{
				PatronID:     cmd.GetPatronId(),
				Reason:       cmd.GetReason(),
				OverriddenBy: cmd.GetOverriddenBy(),
				OverriddenAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(bus, overrideHandler); err != nil {
		return err
	}

	// Internal policy-only command (excluded from public/commands/).
	if err := RegisterAutoSuspendCommandHandler(bus, adapter); err != nil {
		return err
	}

	eraseHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *cmdv1.ErasePatronData) string { return cmd.GetPatronId() },
		func(s domain.Patron, cmd *cmdv1.ErasePatronData) ([]any, error) {
			ts := protohelp.TimeFromProto(cmd.GetErasedAt())
			if ts.IsZero() {
				ts = time.Now().UTC()
			}
			return domain.DecideErasePatronData(s, domain.ErasePatronData{
				PatronID: cmd.GetPatronId(),
				ErasedAt: ts,
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, eraseHandler)
}

// RegisterAutoSuspendCommandHandler binds the internal policy-only SuspendPatronForUnpaidFines command.
// When an overdue return carries a historical timestamp earlier than the patron's last state change,
// advance SuspendedAt past s.UpdatedAt so downstream monotonic eligibility sync in loans never drops the suspension.
func RegisterAutoSuspendCommandHandler(bus *command.Bus, adapter persistence.Adapter[domain.Patron, any]) error {
	autoSuspendHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.SuspendPatronForUnpaidFines) string { return cmd.PatronID },
		func(s domain.Patron, cmd domain.SuspendPatronForUnpaidFines) ([]any, error) {
			if s.Status == domain.StatusActive && !s.UpdatedAt.IsZero() && cmd.SuspendedAt.Before(s.UpdatedAt) {
				cmd.SuspendedAt = s.UpdatedAt.Add(time.Microsecond)
			}
			return domain.DecideSuspendPatronForUnpaidFines(s, cmd)
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, autoSuspendHandler)
}

// RegisterQueryHandlers binds all public patrons queries onto bus.
func RegisterQueryHandlers(bus *query.Bus, qs *patronsdb.QueryStore) error {
	if err := query.Register(bus, cqrsbus.QryFunc[*qryv1.GetPatron, *qryv1.PatronProfile](func(ctx context.Context, q *qryv1.GetPatron) (*qryv1.PatronProfile, error) {
		if _, err := uuid.Parse(q.GetPatronId()); err != nil {
			return nil, public.ErrInvalidRequest
		}
		row, err := qs.GetPatron(ctx, q.GetPatronId())
		if errors.Is(err, patronsdb.ErrNotFound) {
			return nil, public.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return toProtoProfile(row), nil
	})); err != nil {
		return err
	}

	return query.Register(bus, cqrsbus.QryFunc[*qryv1.ListPatrons, *qryv1.ListPatronsResponse](func(ctx context.Context, q *qryv1.ListPatrons) (*qryv1.ListPatronsResponse, error) {
		rows, total, err := qs.ListPatrons(ctx, int(q.GetLimit()), int(q.GetOffset()))
		if err != nil {
			return nil, err
		}
		out := make([]*qryv1.PatronProfile, 0, len(rows))
		for _, r := range rows {
			out = append(out, toProtoProfile(r))
		}
		return &qryv1.ListPatronsResponse{
			Patrons: out,
			Total:   protohelp.ClampInt32(total),
		}, nil
	}))
}

func toProtoProfile(r patronsdb.PatronProfileRow) *qryv1.PatronProfile {
	return &qryv1.PatronProfile{
		PatronId:           r.PatronID,
		FullName:           r.FullName,
		Status:             r.Status,
		Email:              r.Email,
		Phone:              r.Phone,
		Address:            r.Address,
		SuspensionReason:   r.SuspensionReason,
		RegisteredAt:       protohelp.ProtoFromTime(r.RegisteredAt),
		UpdatedAt:          protohelp.ProtoFromTime(r.UpdatedAt),
		Version:            r.Version,
		LastOverrideReason: r.LastOverrideReason,
		LastOverriddenBy:   r.LastOverriddenBy,
		LastOverriddenAt:   protohelp.ProtoFromTimePtr(r.LastOverriddenAt),
	}
}
