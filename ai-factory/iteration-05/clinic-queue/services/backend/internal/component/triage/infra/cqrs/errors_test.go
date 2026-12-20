package cqrs_test

import (
	"errors"
	"testing"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain"
	triagecqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/cqrs"
	triagecommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/public/commands"
)

func TestClassifyErrorMapsErasureSentinel(t *testing.T) {
	err := triagecqrs.ClassifyError(domain.ErrPatientContactErased)
	if err == nil {
		t.Fatal("expected classified error, got nil")
	}
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection classification, got %v", err)
	}
	if !errors.Is(err, triagecommands.ErrPatientContactErased) {
		t.Fatalf("expected public sentinel %v, got %v", triagecommands.ErrPatientContactErased, err)
	}
}

func TestClassifyErrorMapsInvalidErasureSentinel(t *testing.T) {
	err := triagecqrs.ClassifyError(domain.ErrInvalidErasure)
	if err == nil {
		t.Fatal("expected classified error, got nil")
	}
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection classification, got %v", err)
	}
	if !errors.Is(err, triagecommands.ErrInvalidErasure) {
		t.Fatalf("expected public sentinel %v, got %v", triagecommands.ErrInvalidErasure, err)
	}
}
