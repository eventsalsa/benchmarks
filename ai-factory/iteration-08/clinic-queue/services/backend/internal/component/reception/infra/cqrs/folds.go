package cqrs

import (
	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

func foldPatientEvents(streamID string, events []v1.Event) domain.PatientState {
	state := domain.InitialPatient(streamID)
	for _, event := range events {
		state = domain.EvolvePatient(state, event)
	}
	return state
}

func advancePatient(state domain.PatientState, events []v1.Event) domain.PatientState {
	for _, event := range events {
		state = domain.EvolvePatient(state, event)
	}
	return state
}

func foldQueueEntryEvents(streamID string, events []v1.Event) domain.QueueEntryState {
	state := domain.InitialQueueEntry(streamID)
	for _, event := range events {
		state = domain.EvolveQueueEntry(state, event)
	}
	return state
}

func advanceQueueEntry(state domain.QueueEntryState, events []v1.Event) domain.QueueEntryState {
	for _, event := range events {
		state = domain.EvolveQueueEntry(state, event)
	}
	return state
}

func foldKioskTokenEvents(streamID string, events []v1.Event) domain.KioskTokenState {
	state := domain.InitialKioskToken(streamID)
	for _, event := range events {
		state = domain.EvolveKioskToken(state, event)
	}
	return state
}

func advanceKioskToken(state domain.KioskTokenState, events []v1.Event) domain.KioskTokenState {
	for _, event := range events {
		state = domain.EvolveKioskToken(state, event)
	}
	return state
}
