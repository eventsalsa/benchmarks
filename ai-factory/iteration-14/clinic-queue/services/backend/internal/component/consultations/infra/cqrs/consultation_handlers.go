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

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conpersist "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	consultationscommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consultationsqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// RegisterConsultationHandlers registers internal policy commands, public commands, and read-side queries.
func RegisterConsultationHandlers(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	store *conpersist.ConsultationStore,
	consultationAdapter persistence.Adapter[domain.Consultation, any],
	privacyAdapter persistence.Adapter[domain.PatientPrivacyRecord, any],
	queries *conpersist.ConsultationQueries,
) error {
	// Internal policy-only commands (excluded from public/commands/).
	if err := command.Register(cmdBus, command.Func[domain.PrepareConsultation](store.Prepare)); err != nil {
		return err
	}
	eraseHandler, err := persistence.NewCommandHandler(
		privacyAdapter,
		func(cmd domain.EraseConsultationPatientData) string { return cmd.PatientID },
		domain.DecideEraseConsultationPatientData,
	)
	if err != nil {
		return fmt.Errorf("erase consultation patient data handler: %w", err)
	}
	if err := command.Register(cmdBus, eraseHandler); err != nil {
		return err
	}

	// Public clinician commands.
	startHandler, err := persistence.NewCommandHandler(
		consultationAdapter,
		func(cmd *consultationscommandsv1.StartConsultation) string { return cmd.GetConsultationId() },
		func(s domain.Consultation, cmd *consultationscommandsv1.StartConsultation) ([]any, error) {
			if cmd == nil {
				return nil, domain.ErrInvalidConsultationInput
			}
			var startedAt time.Time
			if ts := cmd.GetStartedAt(); ts != nil && ts.IsValid() {
				startedAt = ts.AsTime()
			}
			return domain.DecideStartConsultation(s, domain.StartConsultation{
				ConsultationID: cmd.GetConsultationId(),
				ClinicianID:    cmd.GetClinicianId(),
				StartedAt:      startedAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("start consultation handler: %w", err)
	}
	if err := command.Register(cmdBus, startHandler); err != nil {
		return err
	}

	if err := command.Register(cmdBus, command.Func[*consultationscommandsv1.RecordConsultationNote](func(ctx context.Context, cmd *consultationscommandsv1.RecordConsultationNote) error {
		if cmd == nil {
			return domain.ErrInvalidConsultationInput
		}
		var recordedAt time.Time
		if ts := cmd.GetRecordedAt(); ts != nil && ts.IsValid() {
			recordedAt = ts.AsTime()
		}
		return store.RecordNote(ctx, domain.RecordConsultationNote{
			ConsultationID: cmd.GetConsultationId(),
			NoteID:         cmd.GetNoteId(),
			ClinicianID:    cmd.GetClinicianId(),
			NoteText:       cmd.GetNoteText(),
			RecordedAt:     recordedAt,
		})
	})); err != nil {
		return err
	}

	if err := command.Register(cmdBus, command.Func[*consultationscommandsv1.RecordConsultationOutcome](func(ctx context.Context, cmd *consultationscommandsv1.RecordConsultationOutcome) error {
		if cmd == nil {
			return domain.ErrInvalidConsultationInput
		}
		var recordedAt time.Time
		if ts := cmd.GetRecordedAt(); ts != nil && ts.IsValid() {
			recordedAt = ts.AsTime()
		}
		return store.RecordOutcome(ctx, domain.RecordConsultationOutcome{
			ConsultationID: cmd.GetConsultationId(),
			ClinicianID:    cmd.GetClinicianId(),
			OutcomeCode:    cmd.GetOutcomeCode(),
			OutcomeSummary: cmd.OutcomeSummary,
			RecordedAt:     recordedAt,
		})
	})); err != nil {
		return err
	}

	if err := command.Register(cmdBus, command.Func[*consultationscommandsv1.CompleteConsultation](func(ctx context.Context, cmd *consultationscommandsv1.CompleteConsultation) error {
		if cmd == nil {
			return domain.ErrInvalidConsultationInput
		}
		var completedAt time.Time
		if ts := cmd.GetCompletedAt(); ts != nil && ts.IsValid() {
			completedAt = ts.AsTime()
		}
		return store.Complete(ctx, domain.CompleteConsultation{
			ConsultationID:    cmd.GetConsultationId(),
			ClinicianID:       cmd.GetClinicianId(),
			CompletedAt:       completedAt,
			ReferralSpecialty: cmd.ReferralSpecialty,
			ReferralNotes:     cmd.ReferralNotes,
		})
	})); err != nil {
		return err
	}

	// Read-only queries.
	if err := query.Register(queryBus, query.Func[*consultationsqueriesv1.GetConsultationSummary, *consultationsqueriesv1.ConsultationSummary](func(ctx context.Context, q *consultationsqueriesv1.GetConsultationSummary) (*consultationsqueriesv1.ConsultationSummary, error) {
		row, qErr := queries.GetConsultationSummary(ctx, q.GetConsultationId())
		if qErr != nil {
			return nil, qErr
		}
		return toSummaryPB(row), nil
	})); err != nil {
		return err
	}

	if err := query.Register(queryBus, query.Func[*consultationsqueriesv1.ListConsultationSummaries, *consultationsqueriesv1.ConsultationSummaryList](func(ctx context.Context, q *consultationsqueriesv1.ListConsultationSummaries) (*consultationsqueriesv1.ConsultationSummaryList, error) {
		rows, total, qErr := queries.ListConsultationSummaries(ctx, q.PatientId, q.QueueEntryId, q.Status, int(q.GetLimit()), int(q.GetOffset()))
		if qErr != nil {
			if errors.Is(qErr, pagination.ErrInvalidPage) {
				return nil, conpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		out := make([]*consultationsqueriesv1.ConsultationSummary, 0, len(rows))
		for i := range rows {
			out = append(out, toSummaryPB(rows[i]))
		}
		return &consultationsqueriesv1.ConsultationSummaryList{Items: out, Total: total}, nil
	})); err != nil {
		return err
	}

	return query.Register(queryBus, query.Func[*consultationsqueriesv1.ListConsultationNotes, *consultationsqueriesv1.ConsultationNoteList](func(ctx context.Context, q *consultationsqueriesv1.ListConsultationNotes) (*consultationsqueriesv1.ConsultationNoteList, error) {
		rows, total, qErr := queries.ListConsultationNotes(ctx, q.GetConsultationId(), int(q.GetLimit()), int(q.GetOffset()))
		if qErr != nil {
			if errors.Is(qErr, pagination.ErrInvalidPage) {
				return nil, conpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		out := make([]*consultationsqueriesv1.ConsultationNoteView, 0, len(rows))
		for i := range rows {
			r := rows[i]
			out = append(out, &consultationsqueriesv1.ConsultationNoteView{
				NoteId:         r.NoteID,
				ConsultationId: r.ConsultationID,
				ClinicianId:    r.ClinicianID,
				NoteText:       r.NoteText,
				Redacted:       r.Redacted,
				RecordedAt:     timestamppb.New(r.RecordedAt.UTC()),
			})
		}
		return &consultationsqueriesv1.ConsultationNoteList{Items: out, Total: total}, nil
	}))
}

func toSummaryPB(r conpersist.ConsultationSummaryRow) *consultationsqueriesv1.ConsultationSummary {
	pb := &consultationsqueriesv1.ConsultationSummary{
		ConsultationId:     r.ConsultationID,
		QueueEntryId:       r.QueueEntryID,
		PatientId:          r.PatientID,
		TriagePriority:     r.TriagePriority,
		Status:             r.Status,
		CalledBy:           r.CalledBy,
		ClinicianId:        r.ClinicianID,
		OutcomeCode:        r.OutcomeCode,
		OutcomeSummary:     r.OutcomeSummary,
		ReferralSpecialty:  r.ReferralSpecialty,
		ReferralNotes:      r.ReferralNotes,
		PersonalDataErased: r.PersonalDataErased,
		CalledAt:           timestamppb.New(r.CalledAt.UTC()),
	}
	if r.StartedAt != nil {
		pb.StartedAt = timestamppb.New(r.StartedAt.UTC())
	}
	if r.CompletedAt != nil {
		pb.CompletedAt = timestamppb.New(r.CompletedAt.UTC())
	}
	return pb
}
