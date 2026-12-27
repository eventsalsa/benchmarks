// Package persistence implements state-based PostgreSQL repositories, field-level
// envelope encryption, GDPR erasure scrubbing, and read-model queries for consultations.
package persistence

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// PatientKeyScope is the erasable DEK scope name keyed by patient_id.
const PatientKeyScope = "patient_pii"

// KeyInvalidator invalidates cached DEKs strictly after a successful erasure commit.
type KeyInvalidator interface {
	Invalidate()
}

// OutboxWriter writes consultations integration contract messages inside an explicit pgx.Tx.
type OutboxWriter interface {
	PublishReferralRequested(ctx context.Context, tx pgx.Tx, consultationID, queueEntryID, patientID, referralSpecialty, requestedBy string, requestedAt time.Time) error
}
