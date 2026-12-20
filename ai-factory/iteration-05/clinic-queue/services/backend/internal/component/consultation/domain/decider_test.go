package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

func validStart() domain.StartConsultation {
	return domain.StartConsultation{
		ConsultationID: "ticket-1",
		TicketID:       "ticket-1",
		PatientID:      "patient-1",
		Priority:       domain.PriorityUrgent,
		StartedAt:      time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
	}
}

func startedEvent() eventsv1.ConsultationStarted {
	cmd := validStart()
	return eventsv1.ConsultationStarted{
		ConsultationID: cmd.ConsultationID,
		TicketID:       cmd.TicketID,
		PatientID:      cmd.PatientID,
		Priority:       cmd.Priority,
		StartedAt:      cmd.StartedAt,
	}
}

func completedEvent() eventsv1.ConsultationCompleted {
	return eventsv1.ConsultationCompleted{
		ConsultationID: "ticket-1",
		PhysicianID:    "physician-1",
		Disposition:    domain.DispositionDischarged,
		CompletedAt:    time.Date(2026, 1, 2, 10, 45, 0, 0, time.UTC),
	}
}

func validComplete() domain.CompleteConsultation {
	return domain.CompleteConsultation{
		ConsultationID: "ticket-1",
		PhysicianID:    "physician-1",
		Disposition:    domain.DispositionDischarged,
		CompletedAt:    time.Date(2026, 1, 2, 10, 45, 0, 0, time.UTC),
	}
}

func validHandOver() domain.HandOverConsultation {
	return domain.HandOverConsultation{
		ConsultationID:  "ticket-1",
		FromPhysicianID: "physician-1",
		ToPhysicianID:   "physician-2",
		Reason:          "shift change",
		HandedOverAt:    time.Date(2026, 1, 2, 10, 30, 0, 0, time.UTC),
	}
}

func handedOverEvent() eventsv1.ConsultationHandedOver {
	cmd := validHandOver()
	return eventsv1.ConsultationHandedOver{
		ConsultationID:  cmd.ConsultationID,
		FromPhysicianID: cmd.FromPhysicianID,
		ToPhysicianID:   cmd.ToPhysicianID,
		Reason:          cmd.Reason,
		HandedOverAt:    cmd.HandedOverAt,
	}
}

func TestConsultationDomainRules(t *testing.T) {
	spec := spectest.For(t, domain.Initial, domain.Evolve)

	t.Run("Rule1_PolicyMapsNoticeToStartConsultation", func(t *testing.T) {
		notice := domain.PatientTriagedNotice{
			TicketID:   "ticket-1",
			PatientID:  "patient-1",
			Priority:   domain.PriorityCritical,
			AssessedAt: time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}
		cmd, err := domain.HandlePatientTriagedNotice(notice)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cmd.ConsultationID != notice.TicketID || cmd.TicketID != notice.TicketID ||
			cmd.PatientID != notice.PatientID || cmd.Priority != notice.Priority ||
			!cmd.StartedAt.Equal(notice.AssessedAt) {
			t.Fatalf("unexpected StartConsultation: %+v", cmd)
		}
	})

	t.Run("Rule2_StartRequiresValidFields", func(t *testing.T) {
		cases := map[string]func(*domain.StartConsultation){
			"blank consultation_id": func(c *domain.StartConsultation) { c.ConsultationID = "  " },
			"blank ticket_id":       func(c *domain.StartConsultation) { c.TicketID = " " },
			"blank patient_id":      func(c *domain.StartConsultation) { c.PatientID = "" },
			"invalid priority":      func(c *domain.StartConsultation) { c.Priority = "high" },
			"zero started_at":       func(c *domain.StartConsultation) { c.StartedAt = time.Time{} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validStart()
				mutate(&cmd)
				spec.When("ticket-1", cmd, domain.DecideStartConsultation).
					ThenErrorIs(domain.ErrInvalidStart)
			})
		}

		for _, priority := range []string{domain.PriorityCritical, domain.PriorityUrgent, domain.PriorityStandard} {
			t.Run("accepted priority "+priority, func(t *testing.T) {
				cmd := validStart()
				cmd.Priority = priority
				spec.When("ticket-1", cmd, domain.DecideStartConsultation).
					Then(eventsv1.ConsultationStarted{
						ConsultationID: cmd.ConsultationID,
						TicketID:       cmd.TicketID,
						PatientID:      cmd.PatientID,
						Priority:       priority,
						StartedAt:      cmd.StartedAt,
					})
			})
		}
	})

	t.Run("Rule3_StartOnNewConsultationEmitsAndTransitions", func(t *testing.T) {
		cmd := validStart()
		spec.When("ticket-1", cmd, domain.DecideStartConsultation).
			Then(eventsv1.ConsultationStarted{
				ConsultationID: cmd.ConsultationID,
				TicketID:       cmd.TicketID,
				PatientID:      cmd.PatientID,
				Priority:       cmd.Priority,
				StartedAt:      cmd.StartedAt,
			}).
			ThenState(func(state domain.Consultation) {
				if state.Status != domain.StatusStarted {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusStarted)
				}
			})
	})

	t.Run("Rule4_StartOnStartedOrCompletedIsIdempotentNoop", func(t *testing.T) {
		spec.Given(startedEvent()).
			When("ticket-1", validStart(), domain.DecideStartConsultation).
			ThenNoEvents()
		spec.Given(startedEvent(), completedEvent()).
			When("ticket-1", validStart(), domain.DecideStartConsultation).
			ThenNoEvents()
	})

	t.Run("Rule5_HandOverRequiresStartedConsultation", func(t *testing.T) {
		spec.When("ticket-1", validHandOver(), domain.DecideHandOverConsultation).
			ThenErrorIs(domain.ErrConsultationNotStarted)
		spec.Given(startedEvent(), completedEvent()).
			When("ticket-1", validHandOver(), domain.DecideHandOverConsultation).
			ThenErrorIs(domain.ErrConsultationAlreadyCompleted)
	})

	t.Run("Rule6_HandOverValidatesPhysiciansReasonAndTimestamp", func(t *testing.T) {
		cases := map[string]func(*domain.HandOverConsultation){
			"blank from_physician_id": func(c *domain.HandOverConsultation) { c.FromPhysicianID = "  " },
			"blank to_physician_id":   func(c *domain.HandOverConsultation) { c.ToPhysicianID = "" },
			"same physician":          func(c *domain.HandOverConsultation) { c.ToPhysicianID = c.FromPhysicianID },
			"blank reason":            func(c *domain.HandOverConsultation) { c.Reason = "\t" },
			"zero handed_over_at":     func(c *domain.HandOverConsultation) { c.HandedOverAt = time.Time{} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validHandOver()
				mutate(&cmd)
				spec.Given(startedEvent()).
					When("ticket-1", cmd, domain.DecideHandOverConsultation).
					ThenErrorIs(domain.ErrInvalidHandover)
			})
		}
	})

	t.Run("Rule7_ValidHandOverEmitsAndAssignsPhysician", func(t *testing.T) {
		cmd := validHandOver()
		cmd.FromPhysicianID = " physician-1 "
		cmd.ToPhysicianID = " physician-2 "
		cmd.Reason = " shift change "
		spec.Given(startedEvent()).
			When("ticket-1", cmd, domain.DecideHandOverConsultation).
			Then(eventsv1.ConsultationHandedOver{
				ConsultationID:  "ticket-1",
				FromPhysicianID: "physician-1",
				ToPhysicianID:   "physician-2",
				Reason:          "shift change",
				HandedOverAt:    cmd.HandedOverAt,
			}).
			ThenState(func(state domain.Consultation) {
				if state.AssignedPhysicianID != "physician-2" {
					t.Fatalf("assigned physician = %q, want physician-2", state.AssignedPhysicianID)
				}
				if state.Status != domain.StatusStarted {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusStarted)
				}
			})
	})

	t.Run("Rule8_CompleteRequiresStartedConsultation", func(t *testing.T) {
		spec.When("ticket-1", validComplete(), domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationNotStarted)
	})

	t.Run("Rule9_CompleteOnCompletedIsRejected", func(t *testing.T) {
		spec.Given(startedEvent(), completedEvent()).
			When("ticket-1", validComplete(), domain.DecideCompleteConsultation).
			ThenErrorIs(domain.ErrConsultationAlreadyCompleted)
	})

	t.Run("Rule10_CompleteValidatesPhysicianDispositionAndTimestamp", func(t *testing.T) {
		cases := map[string]func(*domain.CompleteConsultation){
			"blank physician_id": func(c *domain.CompleteConsultation) { c.PhysicianID = "  " },
			"invalid disposition": func(c *domain.CompleteConsultation) {
				c.Disposition = "observation"
			},
			"zero completed_at": func(c *domain.CompleteConsultation) { c.CompletedAt = time.Time{} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validComplete()
				mutate(&cmd)
				spec.Given(startedEvent()).
					When("ticket-1", cmd, domain.DecideCompleteConsultation).
					ThenErrorIs(domain.ErrInvalidCompletion)
			})
		}

		for _, disposition := range []string{
			domain.DispositionDischarged,
			domain.DispositionAdmitted,
			domain.DispositionReferred,
		} {
			t.Run("accepted disposition "+disposition, func(t *testing.T) {
				cmd := validComplete()
				cmd.Disposition = disposition
				spec.Given(startedEvent()).
					When("ticket-1", cmd, domain.DecideCompleteConsultation).
					Then(eventsv1.ConsultationCompleted{
						ConsultationID: "ticket-1",
						PhysicianID:    cmd.PhysicianID,
						Disposition:    disposition,
						CompletedAt:    cmd.CompletedAt,
					})
			})
		}
	})

	t.Run("Rule11_ValidCompleteEmitsAndTransitions", func(t *testing.T) {
		cmd := validComplete()
		spec.Given(startedEvent()).
			When("ticket-1", cmd, domain.DecideCompleteConsultation).
			Then(eventsv1.ConsultationCompleted{
				ConsultationID: "ticket-1",
				PhysicianID:    cmd.PhysicianID,
				Disposition:    domain.DispositionDischarged,
				CompletedAt:    cmd.CompletedAt,
			}).
			ThenState(func(state domain.Consultation) {
				if state.Status != domain.StatusCompleted {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusCompleted)
				}
				if state.Disposition != domain.DispositionDischarged {
					t.Fatalf("disposition = %q, want %q", state.Disposition, domain.DispositionDischarged)
				}
			})
	})
}
