package domain

import (
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// KioskCredentialLockoutPolicy returns a RevokeKioskCredential command when failed attempts reach the threshold.
func KioskCredentialLockoutPolicy(ev eventsv1.KioskCredentialVerificationFailed) *RevokeKioskCredential {
	if ev.FailedAttempts < KioskLockoutThreshold {
		return nil
	}
	return &RevokeKioskCredential{
		CredentialID: ev.CredentialID,
		Reason:       RevokeReasonLockout,
		RevokedAt:    ev.FailedAt.UTC(),
	}
}

// KioskCredentialErasurePolicy returns RevokeKioskCredential commands for all active credentials of an erased patient.
func KioskCredentialErasurePolicy(ev eventsv1.PatientErased, activeCredentialIDs []string) []RevokeKioskCredential {
	if len(activeCredentialIDs) == 0 {
		return nil
	}
	cmds := make([]RevokeKioskCredential, 0, len(activeCredentialIDs))
	for _, credID := range activeCredentialIDs {
		if credID == "" {
			continue
		}
		cmds = append(cmds, RevokeKioskCredential{
			CredentialID: credID,
			Reason:       RevokeReasonPatientErased,
			RevokedAt:    ev.ErasedAt.UTC(),
		})
	}
	return cmds
}
