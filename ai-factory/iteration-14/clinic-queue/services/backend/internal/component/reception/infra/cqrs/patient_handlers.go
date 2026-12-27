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
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// RegisterPatientHandlers registers RegisterPatient, ErasePatientData, GetPatientSummary, and ListPatientSummaries.
func RegisterPatientHandlers(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	adapter persistence.Adapter[domain.Patient, any],
	queries *recpersist.PatientQueries,
) error {
	regHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.RegisterPatient) string { return cmd.GetPatientId() },
		func(s domain.Patient, cmd *receptioncommandsv1.RegisterPatient) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidPatientDetails
			}
			var regAt time.Time
			if ts := cmd.GetRegisteredAt(); ts != nil && ts.IsValid() {
				regAt = ts.AsTime()
			}
			var email *string
			if cmd.ContactEmail != nil {
				e := cmd.GetContactEmail()
				email = &e
			}
			return domain.DecideRegisterPatient(s, domain.RegisterPatient{
				PatientID:    cmd.GetPatientId(),
				FullName:     cmd.GetFullName(),
				DateOfBirth:  cmd.GetDateOfBirth(),
				ContactPhone: cmd.GetContactPhone(),
				ContactEmail: email,
				RegisteredAt: regAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("register patient handler: %w", err)
	}
	if err := command.Register(cmdBus, regHandler); err != nil {
		return err
	}

	eraseHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.ErasePatientData) string { return cmd.GetPatientId() },
		func(s domain.Patient, cmd *receptioncommandsv1.ErasePatientData) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrPatientNotFound
			}
			var erasedAt time.Time
			if ts := cmd.GetErasedAt(); ts != nil && ts.IsValid() {
				erasedAt = ts.AsTime()
			}
			return domain.DecideErasePatientData(s, domain.ErasePatientData{
				PatientID: cmd.GetPatientId(),
				ErasedAt:  erasedAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("erase patient handler: %w", err)
	}
	if err := command.Register(cmdBus, eraseHandler); err != nil {
		return err
	}

	if err := query.Register(queryBus, query.Func[*receptionqueriesv1.GetPatientSummary, *receptionqueriesv1.PatientSummary](func(ctx context.Context, q *receptionqueriesv1.GetPatientSummary) (*receptionqueriesv1.PatientSummary, error) {
		row, qErr := queries.GetPatientSummary(ctx, q.GetPatientId())
		if qErr != nil {
			if errors.Is(qErr, domain.ErrPatientNotFound) {
				return nil, recpublic.ErrNotFound
			}
			return nil, qErr
		}
		return toPatientSummaryPB(row), nil
	})); err != nil {
		return err
	}

	return query.Register(queryBus, query.Func[*receptionqueriesv1.ListPatientSummaries, *receptionqueriesv1.PatientSummaryList](func(ctx context.Context, q *receptionqueriesv1.ListPatientSummaries) (*receptionqueriesv1.PatientSummaryList, error) {
		rows, total, qErr := queries.ListPatientSummaries(ctx, q.Erased, int(q.GetLimit()), int(q.GetOffset()))
		if qErr != nil {
			if errors.Is(qErr, pagination.ErrInvalidPage) {
				return nil, recpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		out := make([]*receptionqueriesv1.PatientSummary, 0, len(rows))
		for i := range rows {
			out = append(out, toPatientSummaryPB(rows[i]))
		}
		return &receptionqueriesv1.PatientSummaryList{Items: out, Total: total}, nil
	}))
}

func toPatientSummaryPB(r recpersist.PatientSummaryRow) *receptionqueriesv1.PatientSummary {
	pb := &receptionqueriesv1.PatientSummary{
		PatientId:    r.PatientID,
		Erased:       r.Erased,
		FullName:     r.FullName,
		DateOfBirth:  r.DateOfBirth,
		ContactPhone: r.ContactPhone,
		ContactEmail: r.ContactEmail,
		RegisteredAt: timestamppb.New(r.RegisteredAt.UTC()),
	}
	if r.ErasedAt != nil {
		pb.ErasedAt = timestamppb.New(r.ErasedAt.UTC())
	}
	return pb
}
