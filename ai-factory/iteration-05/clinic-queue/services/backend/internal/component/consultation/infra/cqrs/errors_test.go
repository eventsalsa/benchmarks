package cqrs_test

import (
	"errors"
	"testing"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/domain"
	consultationcqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/cqrs"
	consultationcommands "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/public/commands"
)

func TestClassifyErrorMapsInvalidHandoverSentinel(t *testing.T) {
	err := consultationcqrs.ClassifyError(domain.ErrInvalidHandover)
	if err == nil {
		t.Fatal("expected classified error, got nil")
	}
	if !command.IsRejected(err) {
		t.Fatalf("expected rejection classification, got %v", err)
	}
	if !errors.Is(err, consultationcommands.ErrInvalidHandover) {
		t.Fatalf("expected public sentinel %v, got %v", consultationcommands.ErrInvalidHandover, err)
	}
}
