package persistence

//go:generate go tool eventmap-gen -input ../../domain/events -output . -package persistence -upcast PatientCalled.v1->v2 -custom PatientRegistered.FullName,PatientRegistered.Email,PatientRegistered.Phone,PatientRegistered.DateOfBirth,PatientCheckedIn.TriageReason,PatientCalled.v1.TriageReason,PatientCalled.v2.TriageReason,KioskCredentialIssued.SecretMaterial,KioskCredentialRotated.SecretMaterial,FollowUpScheduled.Reason
