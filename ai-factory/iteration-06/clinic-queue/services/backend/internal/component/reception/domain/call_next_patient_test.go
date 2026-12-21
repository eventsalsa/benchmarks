package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

func TestCallNextRule1RequiresClinicAndRoom(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	valid := domain.CallNextPatient{ClinicID: "c-1", Room: "101", CalledAt: fixedNow}

	cases := []struct {
		name   string
		mutate func(*domain.CallNextPatient)
	}{
		{name: "empty clinic_id", mutate: func(c *domain.CallNextPatient) { c.ClinicID = "" }},
		{name: "empty room", mutate: func(c *domain.CallNextPatient) { c.Room = "" }},
		{name: "whitespace clinic_id", mutate: func(c *domain.CallNextPatient) { c.ClinicID = " \t " }},
		{name: "whitespace room", mutate: func(c *domain.CallNextPatient) { c.Room = "  " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := valid
			tc.mutate(&cmd)
			spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
				When("c-1", cmd, domain.DecideCallNextPatient).
				ThenErrorIs(domain.ErrInvalidRoom)
		})
	}
}

func TestCallNextRule2RefusesEmptyQueue(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cmd := domain.CallNextPatient{
		ClinicID: "c-1",
		Room:     "101",
		CalledAt: fixedNow,
	}

	t.Run("no visits checked in", func(t *testing.T) {
		t.Parallel()
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			When("c-1", cmd, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEmpty)
	})

	t.Run("all waiting visits already called", func(t *testing.T) {
		t.Parallel()
		checkedIn := eventsv1.PatientCheckedIn{
			ClinicID:    "c-1",
			VisitID:     "v-1",
			PatientID:   "p-1",
			CheckedInAt: fixedNow,
		}
		called := eventsv1.PatientCalled{
			ClinicID:  "c-1",
			VisitID:   "v-1",
			PatientID: "p-1",
			Room:      "101",
			CalledAt:  fixedNow.Add(time.Minute),
		}
		spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
			Given(checkedIn, called).
			When("c-1", cmd, domain.DecideCallNextPatient).
			ThenErrorIs(domain.ErrQueueEmpty)
	})
}

func TestCallNextRule3PopsEarliestWaitingVisitFIFO(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	first := eventsv1.PatientCheckedIn{
		ClinicID:    "c-1",
		VisitID:     "v-1",
		PatientID:   "p-1",
		CheckedInAt: fixedNow,
	}
	second := eventsv1.PatientCheckedIn{
		ClinicID:    "c-1",
		VisitID:     "v-2",
		PatientID:   "p-2",
		CheckedInAt: fixedNow.Add(time.Minute),
	}
	cmd := domain.CallNextPatient{
		ClinicID: "c-1",
		Room:     "101",
		CalledAt: fixedNow.Add(2 * time.Minute),
	}

	spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
		Given(first, second).
		When("c-1", cmd, domain.DecideCallNextPatient).
		Then(eventsv1.PatientCalled{
			ClinicID:  "c-1",
			VisitID:   "v-1",
			PatientID: "p-1",
			Room:      "101",
			CalledAt:  fixedNow.Add(2 * time.Minute),
		}).
		ThenState(func(state domain.ClinicQueue) {
			if len(state.Entries) != 2 {
				t.Fatalf("entries = %d, want 2", len(state.Entries))
			}
			if state.Entries[0].Status != domain.QueueStatusCalled || state.Entries[0].Room != "101" {
				t.Fatalf("first entry not called: %+v", state.Entries[0])
			}
			if state.Entries[1].Status != domain.QueueStatusWaiting {
				t.Fatalf("second entry should remain waiting: %+v", state.Entries[1])
			}
		})

	// Calling again pops the next waiting visit rather than the already called one.
	spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
		Given(first, second, eventsv1.PatientCalled{
			ClinicID:  "c-1",
			VisitID:   "v-1",
			PatientID: "p-1",
			Room:      "101",
			CalledAt:  fixedNow.Add(2 * time.Minute),
		}).
		When("c-1", domain.CallNextPatient{
			ClinicID: "c-1",
			Room:     "102",
			CalledAt: fixedNow.Add(3 * time.Minute),
		}, domain.DecideCallNextPatient).
		Then(eventsv1.PatientCalled{
			ClinicID:  "c-1",
			VisitID:   "v-2",
			PatientID: "p-2",
			Room:      "102",
			CalledAt:  fixedNow.Add(3 * time.Minute),
		})
}
