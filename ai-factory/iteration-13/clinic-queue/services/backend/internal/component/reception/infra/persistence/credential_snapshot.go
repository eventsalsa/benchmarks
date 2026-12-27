package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// NewKioskCredentialSnapshotCodec returns the JSON codec for KioskCredential snapshots (verifier hash only).
// Accepts both Release 1 (SchemaVersion 1) and Release 2 (SchemaVersion 2) snapshots seamlessly.
func NewKioskCredentialSnapshotCodec() snapshot.Codec[domain.KioskCredential] {
	return snapshot.FuncCodec(
		func(_ context.Context, _ pgx.Tx, meta snapshot.PayloadMeta, state domain.KioskCredential) ([]byte, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return nil, fmt.Errorf("unsupported kiosk_credential snapshot schema version: %d", meta.SchemaVersion)
			}
			return json.Marshal(state)
		},
		func(_ context.Context, _ pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.KioskCredential, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return domain.KioskCredential{}, fmt.Errorf("unsupported kiosk_credential snapshot schema version: %d", meta.SchemaVersion)
			}
			var st domain.KioskCredential
			if err := json.Unmarshal(payload, &st); err != nil {
				return domain.KioskCredential{}, err
			}
			return st, nil
		},
	)
}
