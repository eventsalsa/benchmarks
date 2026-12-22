package cqrs

import (
	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

func foldConsultation(streamID string, events []v1.Event) domain.ConsultationState {
	state := domain.InitialConsultation(streamID)
	for _, event := range events {
		state = domain.EvolveConsultation(state, event)
	}
	return state
}

func advanceConsultation(state domain.ConsultationState, events []v1.Event) domain.ConsultationState {
	for _, event := range events {
		state = domain.EvolveConsultation(state, event)
	}
	return state
}

func foldFollowUp(streamID string, events []v1.Event) domain.FollowUpState {
	state := domain.InitialFollowUp(streamID)
	for _, event := range events {
		state = domain.EvolveFollowUp(state, event)
	}
	return state
}

func advanceFollowUp(state domain.FollowUpState, events []v1.Event) domain.FollowUpState {
	for _, event := range events {
		state = domain.EvolveFollowUp(state, event)
	}
	return state
}

func eraseStreamID(patientID string) string {
	return "erasure:" + patientID
}
