package cqrs

import (
	"context"
	"errors"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/infra/persistence"
	"clinic-queue/backend/internal/component/reception/public/queries"
)

// ListQueueEntriesHandler serves the queue directory read model.
type ListQueueEntriesHandler struct {
	DB   eventsalsaenc.TxBeginner
	Keys *persistence.Keys
}

// Handle lists queue entries and decrypts patient PII with memoized active keys.
func (h *ListQueueEntriesHandler) Handle(
	ctx context.Context,
	q queries.ListQueueEntries,
) ([]queries.QueueEntrySummary, error) {
	var entries []queries.QueueEntrySummary
	err := eventsalsaenc.InReadTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
SELECT queue_entry_id, patient_id, display_name_cipher, reason_cipher, room, status
FROM reception.queue_entries
WHERE ($1 = '' OR patient_id = $1)
ORDER BY updated_at, queue_entry_id`, q.PatientID)
		if err != nil {
			return err
		}
		defer rows.Close()
		sessions := persistence.NewSessionCache(h.Keys.Envelope)
		defer sessions.Close()
		activeKeys := make(map[string]*encryption.EncryptedKey)
		loadKey := func(patientID string) (*encryption.EncryptedKey, error) {
			if key, ok := activeKeys[patientID]; ok {
				return key, nil
			}
			key, err := h.Keys.Store.GetActiveKey(ctx, tx, persistence.PatientKeyScope, patientID)
			if err != nil {
				if errors.Is(err, encryption.ErrKeyNotFound) {
					activeKeys[patientID] = nil
					return nil, nil
				}
				return nil, err
			}
			activeKeys[patientID] = key
			return key, nil
		}
		for rows.Next() {
			var entry queries.QueueEntrySummary
			var displayCipher, reasonCipher string
			if err := rows.Scan(
				&entry.QueueEntryID,
				&entry.PatientID,
				&displayCipher,
				&reasonCipher,
				&entry.Room,
				&entry.Status,
			); err != nil {
				return err
			}
			key, err := loadKey(entry.PatientID)
			if err != nil {
				return err
			}
			displayName, err := h.Keys.DecodeErasableWithKey(ctx, sessions, key, entry.PatientID, "read_display_name", displayCipher)
			if err != nil {
				return err
			}
			reason, err := h.Keys.DecodeErasableWithKey(ctx, sessions, key, entry.PatientID, "read_reason", reasonCipher)
			if err != nil {
				return err
			}
			entry.DisplayName = displayName
			entry.Reason = reason
			entries = append(entries, entry)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}
