//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/cqrs/query"

	conqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	recqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

func actorCtx(slug, role, subject string) context.Context {
	actor := "Receptionist"
	switch role {
	case auth.RoleKiosk:
		actor = "Kiosk"
	case auth.RoleClinician:
		actor = "Clinician"
	case auth.RolePrivacyOfficer:
		actor = "PrivacyOfficer"
	}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{
		Subject: subject,
		Role:    role,
		Actor:   actor,
	})
	if slug != "" {
		ctx = choreo.WithFlowKey(ctx, slug)
	}
	return ctx
}

func uniqueEmail(prefix string) string {
	return fmt.Sprintf("%s-%s@example.test", prefix, uuid.New().String()[:8])
}

func waitUntil(t *testing.T, desc string, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for: %s", timeout, desc)
}

func waitForPatientProfile(t *testing.T, patientID string) {
	t.Helper()
	waitUntil(t, "patient profile "+patientID, 10*time.Second, func() bool {
		v, err := query.Execute[*conqueriesv1.PatientProfileView](context.Background(), env.queryBus, &conqueriesv1.GetPatientProfile{PatientId: patientID})
		return err == nil && v != nil && v.GetPatientId() == patientID
	})
}

func waitForConsultationStatus(t *testing.T, consultID, status string) {
	t.Helper()
	waitUntil(t, "consultation "+consultID+" status="+status, 10*time.Second, func() bool {
		v, err := query.Execute[*conqueriesv1.ConsultationView](context.Background(), env.queryBus, &conqueriesv1.GetConsultation{ConsultationId: consultID})
		return err == nil && v != nil && v.GetStatus() == status
	})
}

func waitForQueueEntryStatus(t *testing.T, queueID, entryID, status string) {
	t.Helper()
	waitUntil(t, "queue entry "+entryID+" status="+status, 10*time.Second, func() bool {
		v, err := query.Execute[*recqueriesv1.QueueEntryView](context.Background(), env.queryBus, &recqueriesv1.GetQueueEntry{QueueId: queueID, EntryId: entryID})
		return err == nil && v != nil && v.GetStatus() == status
	})
}

func waitForKioskCredStatus(t *testing.T, patientID, credID, status string) {
	t.Helper()
	waitUntil(t, "kiosk cred "+credID+" status="+status, 10*time.Second, func() bool {
		v, err := query.Execute[*recqueriesv1.KioskCredentialListView](context.Background(), env.queryBus, &recqueriesv1.ListKioskCredentials{PatientId: patientID})
		if err != nil {
			return false
		}
		for _, c := range v.GetCredentials() {
			if c.GetCredentialId() == credID && c.GetStatus() == status {
				return true
			}
		}
		return false
	})
}

func waitForPatientErasedInConsultations(t *testing.T, patientID string) {
	t.Helper()
	waitUntil(t, "consultations patient erased "+patientID, 10*time.Second, func() bool {
		v, err := query.Execute[*conqueriesv1.PatientProfileView](context.Background(), env.queryBus, &conqueriesv1.GetPatientProfile{PatientId: patientID})
		return err == nil && v != nil && v.GetErased()
	})
}

func tsNow() *timestamppb.Timestamp {
	return timestamppb.New(time.Now().UTC())
}
