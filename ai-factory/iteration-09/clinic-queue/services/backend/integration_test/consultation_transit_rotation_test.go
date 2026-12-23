//go:build integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"clinicqueue.dev/backend/internal/bootstrap"
	events "clinicqueue.dev/backend/internal/component/reception/public/events"
)

func TestConsultationAcceptsHistoricalTransitKEK(t *testing.T) {
	cfg := testConfig()
	historicalKEKID := "reception-consultation-transit-v1"
	historicalMasterKey := make([]byte, 32)
	for i := range historicalMasterKey {
		historicalMasterKey[i] = byte(100 + i)
	}
	cfg.TransitHistoricalKeys = map[string][]byte{historicalKEKID: historicalMasterKey}
	env := newTestEnvWithConfig(t, cfg, bootstrap.Hooks{})

	historicalPatientID := unique("historical-transit")
	historicalEventID := uuid.NewString()
	historicalPayload := sealedRegistrationContractPayloadWithKey(
		t, historicalKEKID, historicalMasterKey, historicalEventID,
		historicalPatientID, "Historical Patient", "1970-01-02", historicalPatientID+"@example.com", "555-4444",
	)
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, historicalEventID, historicalPayload)
	waitForConsultationPatient(env, historicalPatientID, "registered")
	var profile struct {
		Status   string `json:"status"`
		FullName string `json:"fullName"`
		Email    string `json:"email"`
	}
	env.mustJSON(http.MethodGet, "/consultation-patients/"+historicalPatientID, clinicianToken, nil, nil, http.StatusOK, &profile)
	if profile.Status != "registered" || profile.FullName != "Historical Patient" || profile.Email != historicalPatientID+"@example.com" {
		t.Fatalf("historical transit contract profile mismatch: %+v", profile)
	}

	activePatientID := unique("active-transit")
	activeEventID := uuid.NewString()
	activePayload := sealedRegistrationContractPayload(t, env.cfg, activeEventID, activePatientID, "Active Patient", "1980-01-02", activePatientID+"@example.com", "555-5555")
	publishRawContract(t, env, events.PatientRegisteredTopic, events.PatientRegisteredType, activeEventID, activePayload)
	waitForConsultationPatient(env, activePatientID, "registered")
}
