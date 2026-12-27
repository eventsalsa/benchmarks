package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// NewClinicQueueSnapshotCodec returns the JSON codec for non-PII ClinicQueue snapshots.
// Accepts both Release 1 (SchemaVersion 1) and Release 2 (SchemaVersion 2) snapshots seamlessly.
func NewClinicQueueSnapshotCodec() snapshot.Codec[domain.ClinicQueue] {
	return snapshot.FuncCodec(
		func(_ context.Context, _ pgx.Tx, meta snapshot.PayloadMeta, state domain.ClinicQueue) ([]byte, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return nil, fmt.Errorf("unsupported clinic_queue snapshot schema version: %d", meta.SchemaVersion)
			}
			return json.Marshal(state)
		},
		func(_ context.Context, _ pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.ClinicQueue, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return domain.ClinicQueue{}, fmt.Errorf("unsupported clinic_queue snapshot schema version: %d", meta.SchemaVersion)
			}
			var st domain.ClinicQueue
			if err := json.Unmarshal(payload, &st); err != nil {
				return domain.ClinicQueue{}, err
			}
			if st.Entries == nil {
				st.Entries = make(map[string]domain.QueueEntry)
			}
			return st, nil
		},
	)
}
