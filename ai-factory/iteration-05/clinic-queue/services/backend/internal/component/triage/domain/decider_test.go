package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain"
	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

func validCheckIn() domain.CheckInPatient {
	return domain.CheckInPatient{
		TicketID:     "ticket-1",
		PatientID:    "patient-1",
		PatientName:  "Ada Lovelace",
		ContactPhone: "+1-555-0100",
		Complaint:    "Fever",
		CheckedInAt:  time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
	}
}

func checkedInEvent() eventsv1.PatientCheckedIn {
	cmd := validCheckIn()
	return eventsv1.PatientCheckedIn{
		TicketID:     cmd.TicketID,
		PatientID:    cmd.PatientID,
		PatientName:  cmd.PatientName,
		ContactPhone: cmd.ContactPhone,
		Complaint:    cmd.Complaint,
		CheckedInAt:  cmd.CheckedInAt,
	}
}

func validAssess() domain.AssessTriage {
	return domain.AssessTriage{
		TicketID:       "ticket-1",
		Priority:       domain.PriorityUrgent,
		HeartRateBPM:   110,
		TemperatureC10: 385,
		AssessedBy:     "nurse-1",
		AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
	}
}

func validErase() domain.ErasePatientContact {
	return domain.ErasePatientContact{
		TicketID: "ticket-1",
		ErasedAt: time.Date(2026, 1, 2, 10, 30, 0, 0, time.UTC),
	}
}

func erasedEvent() eventsv1.PatientContactErased {
	cmd := validErase()
	return eventsv1.PatientContactErased{
		TicketID:  cmd.TicketID,
		PatientID: "patient-1",
		ErasedAt:  cmd.ErasedAt,
	}
}

func TestTriageDomainRules(t *testing.T) {
	spec := spectest.For(t, domain.Initial, domain.Evolve)

	t.Run("Rule1_CheckInRequiresNonEmptyFieldsAndTimestamp", func(t *testing.T) {
		cases := map[string]func(*domain.CheckInPatient){
			"blank ticket_id":     func(c *domain.CheckInPatient) { c.TicketID = "   " },
			"blank patient_id":    func(c *domain.CheckInPatient) { c.PatientID = "   " },
			"blank patient_name":  func(c *domain.CheckInPatient) { c.PatientName = "\t" },
			"blank contact_phone": func(c *domain.CheckInPatient) { c.ContactPhone = " " },
			"blank complaint":     func(c *domain.CheckInPatient) { c.Complaint = "" },
			"zero checked_in_at":  func(c *domain.CheckInPatient) { c.CheckedInAt = time.Time{} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validCheckIn()
				mutate(&cmd)
				spec.When("ticket-1", cmd, domain.DecideCheckInPatient).
					ThenErrorIs(domain.ErrInvalidCheckIn)
			})
		}
	})

	t.Run("Rule2_CheckInOnNewTicketEmitsAndTransitions", func(t *testing.T) {
		cmd := validCheckIn()
		ev := checkedInEvent()
		spec.When("ticket-1", cmd, domain.DecideCheckInPatient).
			Then(ev).
			ThenState(func(state domain.TriageTicket) {
				if state.Status != domain.StatusCheckedIn {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusCheckedIn)
				}
				if state.TicketID != cmd.TicketID || state.PatientID != cmd.PatientID {
					t.Fatalf("unexpected state identity: %+v", state)
				}
			})
	})

	t.Run("Rule2_CheckInOnErasedTicketIsRejected", func(t *testing.T) {
		spec.Given(checkedInEvent(), erasedEvent()).
			When("ticket-1", validCheckIn(), domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrPatientContactErased)
	})

	t.Run("Rule3_CheckInExactRepeatIsIdempotentNoop", func(t *testing.T) {
		spec.Given(checkedInEvent()).
			When("ticket-1", validCheckIn(), domain.DecideCheckInPatient).
			ThenNoEvents()
		spec.Given(checkedInEvent(), eventsv1.PatientTriaged{
			TicketID:       "ticket-1",
			PatientID:      "patient-1",
			Priority:       domain.PriorityUrgent,
			HeartRateBPM:   110,
			TemperatureC10: 385,
			AssessedBy:     "nurse-1",
			AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}).
			When("ticket-1", validCheckIn(), domain.DecideCheckInPatient).
			ThenNoEvents()
	})

	t.Run("Rule4_CheckInDifferentDetailsIsRejected", func(t *testing.T) {
		cases := map[string]func(*domain.CheckInPatient){
			"patient_id":    func(c *domain.CheckInPatient) { c.PatientID = "patient-2" },
			"patient_name":  func(c *domain.CheckInPatient) { c.PatientName = "Grace Hopper" },
			"contact_phone": func(c *domain.CheckInPatient) { c.ContactPhone = "+1-555-0199" },
			"complaint":     func(c *domain.CheckInPatient) { c.Complaint = "Cough" },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validCheckIn()
				mutate(&cmd)
				spec.Given(checkedInEvent()).
					When("ticket-1", cmd, domain.DecideCheckInPatient).
					ThenErrorIs(domain.ErrTicketAlreadyExists)
			})
		}
		spec.Given(checkedInEvent(), eventsv1.PatientTriaged{
			TicketID:       "ticket-1",
			PatientID:      "patient-1",
			Priority:       domain.PriorityStandard,
			HeartRateBPM:   80,
			TemperatureC10: 370,
			AssessedBy:     "nurse-1",
			AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}).
			When("ticket-1", domain.CheckInPatient{
				TicketID:     "ticket-1",
				PatientID:    "patient-1",
				PatientName:  "Ada Lovelace",
				ContactPhone: "+1-555-0100",
				Complaint:    "Different complaint",
				CheckedInAt:  time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC),
			}, domain.DecideCheckInPatient).
			ThenErrorIs(domain.ErrTicketAlreadyExists)
	})

	t.Run("Rule5_ContactPhoneIsPlaintextInDomain", func(t *testing.T) {
		cmd := validCheckIn()
		ev := checkedInEvent()
		spec.When("ticket-1", cmd, domain.DecideCheckInPatient).
			Then(ev).
			ThenState(func(state domain.TriageTicket) {
				if state.ContactPhone != cmd.ContactPhone {
					t.Fatalf("contact phone = %q, want plaintext %q", state.ContactPhone, cmd.ContactPhone)
				}
			})
	})

	t.Run("Rule6_AssessRequiresCheckedInTicket", func(t *testing.T) {
		spec.When("ticket-1", validAssess(), domain.DecideAssessTriage).
			ThenErrorIs(domain.ErrTicketNotCheckedIn)
	})

	t.Run("Rule7_AssessOnTriagedTicketIsRejected", func(t *testing.T) {
		triaged := eventsv1.PatientTriaged{
			TicketID:       "ticket-1",
			PatientID:      "patient-1",
			Priority:       domain.PriorityUrgent,
			HeartRateBPM:   110,
			TemperatureC10: 385,
			AssessedBy:     "nurse-1",
			AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}
		spec.Given(checkedInEvent(), triaged).
			When("ticket-1", validAssess(), domain.DecideAssessTriage).
			ThenErrorIs(domain.ErrAlreadyTriaged)
	})

	t.Run("Rule8_AssessValidatesPriorityVitalsAssessorAndTimestamp", func(t *testing.T) {
		for _, priority := range []string{domain.PriorityCritical, domain.PriorityStandard} {
			t.Run("accepted priority "+priority, func(t *testing.T) {
				cmd := validAssess()
				cmd.Priority = priority
				spec.Given(checkedInEvent()).
					When("ticket-1", cmd, domain.DecideAssessTriage).
					Then(eventsv1.PatientTriaged{
						TicketID:       "ticket-1",
						PatientID:      "patient-1",
						Priority:       priority,
						HeartRateBPM:   cmd.HeartRateBPM,
						TemperatureC10: cmd.TemperatureC10,
						AssessedBy:     "nurse-1",
						AssessedAt:     cmd.AssessedAt,
					})
			})
		}

		cases := map[string]func(*domain.AssessTriage){
			"invalid priority":       func(c *domain.AssessTriage) { c.Priority = "high" },
			"heart rate below range": func(c *domain.AssessTriage) { c.HeartRateBPM = 29 },
			"heart rate above range": func(c *domain.AssessTriage) { c.HeartRateBPM = 251 },
			"temp below range":       func(c *domain.AssessTriage) { c.TemperatureC10 = 319 },
			"temp above range":       func(c *domain.AssessTriage) { c.TemperatureC10 = 441 },
			"blank assessed_by":      func(c *domain.AssessTriage) { c.AssessedBy = "   " },
			"zero assessed_at":       func(c *domain.AssessTriage) { c.AssessedAt = time.Time{} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				cmd := validAssess()
				mutate(&cmd)
				spec.Given(checkedInEvent()).
					When("ticket-1", cmd, domain.DecideAssessTriage).
					ThenErrorIs(domain.ErrInvalidTriage)
			})
		}

		boundaryCases := map[string]func(*domain.AssessTriage){
			"min heart rate": func(c *domain.AssessTriage) { c.HeartRateBPM = 30 },
			"max heart rate": func(c *domain.AssessTriage) { c.HeartRateBPM = 250 },
			"min temp":       func(c *domain.AssessTriage) { c.TemperatureC10 = 320 },
			"max temp":       func(c *domain.AssessTriage) { c.TemperatureC10 = 440 },
		}
		for name, mutate := range boundaryCases {
			t.Run(name, func(t *testing.T) {
				cmd := validAssess()
				mutate(&cmd)
				spec.Given(checkedInEvent()).
					When("ticket-1", cmd, domain.DecideAssessTriage).
					Then(eventsv1.PatientTriaged{
						TicketID:       "ticket-1",
						PatientID:      "patient-1",
						Priority:       cmd.Priority,
						HeartRateBPM:   cmd.HeartRateBPM,
						TemperatureC10: cmd.TemperatureC10,
						AssessedBy:     "nurse-1",
						AssessedAt:     cmd.AssessedAt,
					})
			})
		}
	})

	t.Run("Rule9_ValidAssessEmitsPatientTriagedAndTransitions", func(t *testing.T) {
		cmd := validAssess()
		spec.Given(checkedInEvent()).
			When("ticket-1", cmd, domain.DecideAssessTriage).
			Then(eventsv1.PatientTriaged{
				TicketID:       "ticket-1",
				PatientID:      "patient-1",
				Priority:       domain.PriorityUrgent,
				HeartRateBPM:   110,
				TemperatureC10: 385,
				AssessedBy:     "nurse-1",
				AssessedAt:     cmd.AssessedAt,
			}).
			ThenState(func(state domain.TriageTicket) {
				if state.Status != domain.StatusTriaged {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusTriaged)
				}
				if state.Priority != domain.PriorityUrgent {
					t.Fatalf("priority = %q, want %q", state.Priority, domain.PriorityUrgent)
				}
			})
	})

	t.Run("Rule10_EraseRequiresCheckedInOrTriagedTicket", func(t *testing.T) {
		spec.When("ticket-1", validErase(), domain.DecideErasePatientContact).
			ThenErrorIs(domain.ErrTicketNotCheckedIn)
	})

	t.Run("Rule11_EraseRequiresNonZeroTimestamp", func(t *testing.T) {
		cmd := validErase()
		cmd.ErasedAt = time.Time{}
		spec.Given(checkedInEvent()).
			When("ticket-1", cmd, domain.DecideErasePatientContact).
			ThenErrorIs(domain.ErrInvalidErasure)
	})

	t.Run("Rule12_EraseOnAlreadyErasedTicketIsIdempotentNoop", func(t *testing.T) {
		spec.Given(checkedInEvent(), erasedEvent()).
			When("ticket-1", validErase(), domain.DecideErasePatientContact).
			ThenNoEvents()
		spec.Given(checkedInEvent(), eventsv1.PatientTriaged{
			TicketID:       "ticket-1",
			PatientID:      "patient-1",
			Priority:       domain.PriorityUrgent,
			HeartRateBPM:   110,
			TemperatureC10: 385,
			AssessedBy:     "nurse-1",
			AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}, erasedEvent()).
			When("ticket-1", validErase(), domain.DecideErasePatientContact).
			ThenNoEvents()
	})

	t.Run("Rule13_ValidEraseEmitsAndClearsContact", func(t *testing.T) {
		cmd := validErase()
		spec.Given(checkedInEvent()).
			When("ticket-1", cmd, domain.DecideErasePatientContact).
			Then(eventsv1.PatientContactErased{
				TicketID:  "ticket-1",
				PatientID: "patient-1",
				ErasedAt:  cmd.ErasedAt,
			}).
			ThenState(func(state domain.TriageTicket) {
				if !state.ContactErased {
					t.Fatal("contact erased = false, want true")
				}
				if state.ContactPhone != "" {
					t.Fatalf("contact phone = %q, want empty", state.ContactPhone)
				}
			})

		spec.Given(checkedInEvent(), eventsv1.PatientTriaged{
			TicketID:       "ticket-1",
			PatientID:      "patient-1",
			Priority:       domain.PriorityUrgent,
			HeartRateBPM:   110,
			TemperatureC10: 385,
			AssessedBy:     "nurse-1",
			AssessedAt:     time.Date(2026, 1, 2, 10, 15, 0, 0, time.UTC),
		}).
			When("ticket-1", cmd, domain.DecideErasePatientContact).
			Then(eventsv1.PatientContactErased{
				TicketID:  "ticket-1",
				PatientID: "patient-1",
				ErasedAt:  cmd.ErasedAt,
			}).
			ThenState(func(state domain.TriageTicket) {
				if state.Status != domain.StatusTriaged {
					t.Fatalf("status = %q, want %q", state.Status, domain.StatusTriaged)
				}
				if !state.ContactErased || state.ContactPhone != "" {
					t.Fatalf("erasure state not applied: %+v", state)
				}
			})
	})
}
