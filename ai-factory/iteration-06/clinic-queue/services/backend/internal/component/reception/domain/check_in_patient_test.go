package domain_test

import (
	"testing"
	"time"

	"eventsalsa.dev/spectest"

	"clinicqueue/internal/component/reception/domain"
	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

func TestCheckInRule1RequiresIdentifiers(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	valid := domain.CheckInPatient{
		ClinicID:    "c-1",
		VisitID:     "v-1",
		PatientID:   "p-1",
		CheckedInAt: fixedNow,
	}

	cases := []struct {
		name   string
		mutate func(*domain.CheckInPatient)
	}{
		{name: "empty clinic_id", mutate: func(c *domain.CheckInPatient) { c.ClinicID = "" }},
		{name: "empty visit_id", mutate: func(c *domain.CheckInPatient) { c.VisitID = "" }},
		{name: "empty patient_id", mutate: func(c *domain.CheckInPatient) { c.PatientID = "" }},
		{name: "whitespace clinic_id", mutate: func(c *domain.CheckInPatient) { c.ClinicID = " \t " }},
		{name: "whitespace visit_id", mutate: func(c *domain.CheckInPatient) { c.VisitID = " \n " }},
		{name: "whitespace patient_id", mutate: func(c *domain.CheckInPatient) { c.PatientID = "   " }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := valid
			tc.mutate(&cmd)
			spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
				When("c-1", cmd, domain.DecideCheckInPatient).
				ThenErrorIs(domain.ErrInvalidCheckIn)
		})
	}
}

func TestCheckInRule3IdempotentForWaitingAndCalledVisits(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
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
	cmd := domain.CheckInPatient{
		ClinicID:    "c-1",
		VisitID:     "v-1",
		PatientID:   "p-1",
		CheckedInAt: fixedNow.Add(2 * time.Minute),
	}

	spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
		Given(checkedIn).
		When("c-1", cmd, domain.DecideCheckInPatient).
		ThenNoEvents()

	spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
		Given(checkedIn, called).
		When("c-1", cmd, domain.DecideCheckInPatient).
		ThenNoEvents()
}

func TestCheckInRule4AppendsPatientCheckedIn(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cmd := domain.CheckInPatient{
		ClinicID:    "c-1",
		VisitID:     "v-1",
		PatientID:   "p-1",
		CheckedInAt: fixedNow,
	}

	spectest.For(t, domain.InitialClinicQueue, domain.EvolveClinicQueue).
		When("c-1", cmd, domain.DecideCheckInPatient).
		Then(eventsv1.PatientCheckedIn{
			ClinicID:    "c-1",
			VisitID:     "v-1",
			PatientID:   "p-1",
			CheckedInAt: fixedNow,
		}).
		ThenState(func(state domain.ClinicQueue) {
			if len(state.Entries) != 1 || state.Entries[0].Status != domain.QueueStatusWaiting {
				t.Fatalf("unexpected queue state: %+v", state)
			}
		})
}
