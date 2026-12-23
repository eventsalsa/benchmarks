package projections

import conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"

func New(redacted *conspersistence.RedactedCodec) (conspersistence.Projections, error) {
	return conspersistence.Projections{
		PatientDirectory: NewConsultationPatientDirectoryProjection(redacted),
		Summaries:        NewConsultationSummariesProjection(redacted),
		FollowUps:        NewFollowUpScheduleProjection(redacted),
	}, nil
}
