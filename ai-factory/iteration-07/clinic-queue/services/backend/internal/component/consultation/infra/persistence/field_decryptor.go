package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

// FieldDecryptor decrypts encrypted event fields using a stack-scoped session cache.
type FieldDecryptor struct {
	deps *fieldDeps
}

func NewFieldDecryptor(db DBTX, keyStore *encryptionpostgres.Store, env *envelope.Envelope) *FieldDecryptor {
	return &FieldDecryptor{deps: newFieldDeps(db, keyStore, env)}
}

func (d *FieldDecryptor) Close() {
	d.deps.Close()
}

// DecryptFollowUpInstructions zero-redacts instructions and reports whether the
// patient's encryption key was missing or destroyed.
func (d *FieldDecryptor) DecryptFollowUpInstructions(
	ctx context.Context,
	patientID string,
	raw []byte,
) (string, bool, error) {
	return d.deps.decryptErasableField(
		ctx,
		"patient",
		patientID,
		fieldAAD("FollowUpScheduled", "instructions"),
		json.RawMessage(raw),
	)
}
