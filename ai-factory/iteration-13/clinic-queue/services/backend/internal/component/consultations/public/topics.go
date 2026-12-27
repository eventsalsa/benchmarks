package public

// Cross-context integration contract topics published by consultations.
const (
	TopicConsultationCompleted   = "consultations.integration.consultation_completed.v1"
	TopicConsultationCompletedV2 = "consultations.integration.consultation_completed.v2"

	// BoundedContext is the canonical originating context identifier.
	BoundedContext = "consultations"

	// Integration event contract type name for canonical messaging headers and AAD.
	EventTypeConsultationCompleted = "ConsultationCompleted"
)
