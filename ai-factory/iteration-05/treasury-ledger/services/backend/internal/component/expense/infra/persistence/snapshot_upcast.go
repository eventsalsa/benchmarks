package persistence

import (
	"encoding/json"
	"fmt"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
)

// UpcastSnapshotV1ToV2 migrates SchemaVersion 1 snapshots to SchemaVersion 2 by assigning
// the default cost center to approved expenses.
func UpcastSnapshotV1ToV2(fromSchemaVersion int, payload []byte) ([]byte, error) {
	if fromSchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported snapshot schema version %d", fromSchemaVersion)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, fmt.Errorf("decode schema version 1 snapshot: %w", err)
	}
	if fields == nil {
		fields = make(map[string]json.RawMessage)
	}
	if rawStatus, ok := fields["status"]; ok {
		var status string
		if err := json.Unmarshal(rawStatus, &status); err != nil {
			return nil, fmt.Errorf("decode schema version 1 snapshot status: %w", err)
		}
		if status == string(domain.StatusApproved) {
			costCenter, err := json.Marshal(v2.DefaultCostCenter)
			if err != nil {
				return nil, err
			}
			fields["cost_center"] = costCenter
		}
	}
	upcasted, err := json.Marshal(fields)
	if err != nil {
		return nil, fmt.Errorf("encode schema version 2 snapshot: %w", err)
	}
	return upcasted, nil
}
