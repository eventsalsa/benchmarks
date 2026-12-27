// Package persistence implements state-based PostgreSQL repositories, field-level
// envelope encryption, blind indexes, and read-model queries for reception.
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

// OutboxWriter writes reception integration contract messages inside an explicit pgx.Tx.
type OutboxWriter interface {
	PublishPatientCalledV1(ctx context.Context, tx pgx.Tx, queueEntryID, patientID, calledBy string, calledAt time.Time) error
	PublishPatientCalledV2(ctx context.Context, tx pgx.Tx, queueEntryID, patientID, calledBy string, calledAt time.Time, priority string) error
	PublishPatientErased(ctx context.Context, tx pgx.Tx, patientID string, erasedAt time.Time) error
}
