package domain

import (
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskErasurePolicy maps PatientPersonalDataErased and active credential IDs
// to RevokeKioskCredential follow-up commands.
func KioskErasurePolicy(ev eventsv1.PatientPersonalDataErased, activeCredentialIDs []uuid.UUID) []RevokeKioskCredential {
	if len(activeCredentialIDs) == 0 {
		return nil
	}
	cmds := make([]RevokeKioskCredential, 0, len(activeCredentialIDs))
	for _, cid := range activeCredentialIDs {
		cmds = append(cmds, RevokeKioskCredential{
			CredentialID: cid,
			RevokedAt:    ev.ErasedAt.UTC(),
		})
	}
	return cmds
}
