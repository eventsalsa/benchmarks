package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	recpersist "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// RegisterQueueHandlers registers queue commands (including internal policy-only RecordSpecialistReferral)
// and the queue_board query handler.
func RegisterQueueHandlers(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	queueStore *recpersist.QueueStore,
	adapter persistence.Adapter[domain.QueueEntry, any],
	queries *recpersist.QueueQueries,
) error {
	if err := command.Register(cmdBus, command.Func[*receptioncommandsv1.CheckInPatient](func(ctx context.Context, cmd *receptioncommandsv1.CheckInPatient) error {
		if cmd == nil {
			return domain.ErrInvalidQueuePriority
		}
		var checkedInAt time.Time
		if ts := cmd.GetCheckedInAt(); ts != nil && ts.IsValid() {
			checkedInAt = ts.AsTime()
		}
		principal, hasPrincipal := auth.PrincipalFromContext(ctx)
		return queueStore.CheckIn(ctx, recpersist.CheckInCommand{
			QueueEntryID: cmd.GetQueueEntryId(),
			PatientID:    cmd.GetPatientId(),
			ClinicDay:    cmd.GetClinicDay(),
			Priority:     cmd.GetPriority(),
			CheckedInAt:  checkedInAt,
			IsKiosk:      hasPrincipal && principal.Role == auth.RoleKiosk,
		})
	})); err != nil {
		return err
	}

	escalateHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.EscalateQueueEntryPriority) string { return cmd.GetQueueEntryId() },
		func(s domain.QueueEntry, cmd *receptioncommandsv1.EscalateQueueEntryPriority) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidTriageEscalation
			}
			var escalatedAt time.Time
			if ts := cmd.GetEscalatedAt(); ts != nil && ts.IsValid() {
				escalatedAt = ts.AsTime()
			}
			return domain.DecideEscalateQueueEntryPriority(s, domain.EscalateQueueEntryPriority{
				QueueEntryID: cmd.GetQueueEntryId(),
				NewPriority:  cmd.GetNewPriority(),
				Reason:       cmd.GetReason(),
				EscalatedBy:  cmd.GetEscalatedBy(),
				EscalatedAt:  escalatedAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("escalate queue entry priority handler: %w", err)
	}
	if err := command.Register(cmdBus, escalateHandler); err != nil {
		return err
	}

	// Internal policy-only command (excluded from public/commands/).
	referralHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RecordSpecialistReferral) string { return cmd.QueueEntryID },
		domain.DecideRecordSpecialistReferral,
	)
	if err != nil {
		return fmt.Errorf("record specialist referral handler: %w", err)
	}
	if err := command.Register(cmdBus, referralHandler); err != nil {
		return err
	}

	if err := command.Register(cmdBus, command.Func[*receptioncommandsv1.CallNextPatient](func(ctx context.Context, cmd *receptioncommandsv1.CallNextPatient) error {
		if cmd == nil {
			return domain.ErrNoWaitingPatientInQueue
		}
		var calledAt time.Time
		if ts := cmd.GetCalledAt(); ts != nil && ts.IsValid() {
			calledAt = ts.AsTime()
		}
		_, err := queueStore.CallNext(ctx, recpersist.CallNextCommand{
			ClinicDay: cmd.GetClinicDay(),
			CalledBy:  cmd.GetCalledBy(),
			CalledAt:  calledAt,
		})
		return err
	})); err != nil {
		return err
	}

	cancelHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.CancelQueueEntry) string { return cmd.GetQueueEntryId() },
		func(s domain.QueueEntry, cmd *receptioncommandsv1.CancelQueueEntry) ([]any, error) {
			if cmd == nil || !domain.IsValidCancelReason(cmd.GetReason()) {
				return nil, command.Reject(recpublic.ErrInvalidInput)
			}
			var cancelledAt time.Time
			if ts := cmd.GetCancelledAt(); ts != nil && ts.IsValid() {
				cancelledAt = ts.AsTime()
			}
			return domain.DecideCancelQueueEntry(s, domain.CancelQueueEntry{
				QueueEntryID: cmd.GetQueueEntryId(),
				Reason:       cmd.GetReason(),
				CancelledAt:  cancelledAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("cancel queue entry handler: %w", err)
	}
	if err := command.Register(cmdBus, cancelHandler); err != nil {
		return err
	}

	noShowHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.MarkQueueEntryNoShow) string { return cmd.GetQueueEntryId() },
		func(s domain.QueueEntry, cmd *receptioncommandsv1.MarkQueueEntryNoShow) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrQueueEntryMustBeCalledBeforeNoShow
			}
			var markedAt time.Time
			if ts := cmd.GetMarkedAt(); ts != nil && ts.IsValid() {
				markedAt = ts.AsTime()
			}
			return domain.DecideMarkQueueEntryNoShow(s, domain.MarkQueueEntryNoShow{
				QueueEntryID: cmd.GetQueueEntryId(),
				MarkedAt:     markedAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("no-show queue entry handler: %w", err)
	}
	if err := command.Register(cmdBus, noShowHandler); err != nil {
		return err
	}

	if err := query.Register(queryBus, query.Func[*receptionqueriesv1.GetCalledQueueEntry, *receptionqueriesv1.QueueEntryView](func(ctx context.Context, q *receptionqueriesv1.GetCalledQueueEntry) (*receptionqueriesv1.QueueEntryView, error) {
		var calledAt time.Time
		if ts := q.GetCalledAt(); ts != nil && ts.IsValid() {
			calledAt = ts.AsTime()
		}
		row, qErr := queries.GetCalledQueueEntry(ctx, q.GetClinicDay(), q.GetCalledBy(), calledAt)
		if qErr != nil {
			if errors.Is(qErr, domain.ErrNoWaitingPatientInQueue) {
				return nil, recpublic.ErrNotFound
			}
			if errors.Is(qErr, domain.ErrInvalidClinicDay) {
				return nil, recpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		return toQueueEntryViewPB(row), nil
	})); err != nil {
		return err
	}

	return query.Register(queryBus, query.Func[*receptionqueriesv1.ListQueueBoard, *receptionqueriesv1.QueueBoard](func(ctx context.Context, q *receptionqueriesv1.ListQueueBoard) (*receptionqueriesv1.QueueBoard, error) {
		rows, total, qErr := queries.ListQueueBoard(ctx, q.GetClinicDay(), q.Status, int(q.GetLimit()), int(q.GetOffset()))
		if qErr != nil {
			if errors.Is(qErr, pagination.ErrInvalidPage) || errors.Is(qErr, domain.ErrInvalidClinicDay) {
				return nil, recpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		out := make([]*receptionqueriesv1.QueueEntryView, 0, len(rows))
		for i := range rows {
			out = append(out, toQueueEntryViewPB(rows[i]))
		}
		return &receptionqueriesv1.QueueBoard{Items: out, Total: total}, nil
	}))
}

func toQueueEntryViewPB(r recpersist.QueueBoardRow) *receptionqueriesv1.QueueEntryView {
	item := &receptionqueriesv1.QueueEntryView{
		QueueEntryId:                r.QueueEntryID,
		PatientId:                   r.PatientID,
		ClinicDay:                   r.ClinicDay,
		QueueNumber:                 r.QueueNumber,
		Priority:                    r.Priority,
		Status:                      r.Status,
		CalledBy:                    r.CalledBy,
		CancelReason:                r.CancelReason,
		CheckedInAt:                 timestamppb.New(r.CheckedInAt.UTC()),
		SpecialistReferralRequested: r.SpecialistReferralRequested,
		ReferralSpecialty:           r.ReferralSpecialty,
		LastEscalatedFrom:           r.LastEscalatedFrom,
		LastEscalationReason:        r.LastEscalationReason,
		LastEscalatedBy:             r.LastEscalatedBy,
	}
	if r.CalledAt != nil {
		item.CalledAt = timestamppb.New(r.CalledAt.UTC())
	}
	if r.CancelledAt != nil {
		item.CancelledAt = timestamppb.New(r.CancelledAt.UTC())
	}
	if r.MarkedNoShowAt != nil {
		item.MarkedNoShowAt = timestamppb.New(r.MarkedNoShowAt.UTC())
	}
	if r.ReferralRequestedAt != nil {
		item.ReferralRequestedAt = timestamppb.New(r.ReferralRequestedAt.UTC())
	}
	if r.LastEscalatedAt != nil {
		item.LastEscalatedAt = timestamppb.New(r.LastEscalatedAt.UTC())
	}
	return item
}
