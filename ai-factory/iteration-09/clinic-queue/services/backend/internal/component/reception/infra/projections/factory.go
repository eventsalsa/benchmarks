package projections

import (
	"eventsalsa.dev/encryption/hash"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

func New(codec *recpersistence.EventCodec, redacted *recpersistence.RedactedCodec, hasher *hash.HMACHasher) (recpersistence.Projections, error) {
	return recpersistence.Projections{
		PatientDirectory: NewPatientDirectoryProjection(codec, hasher),
		QueueBoard:       NewQueueBoardProjection(redacted),
		KioskCredentials: NewKioskCredentialsProjection(redacted),
	}, nil
}
