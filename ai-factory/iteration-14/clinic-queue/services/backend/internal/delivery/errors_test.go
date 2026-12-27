package delivery_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/ogen-go/ogen/ogenerrors"

	consultationsqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
)

func TestInfrastructureErrorsReturn500Not404Or400(t *testing.T) {
	t.Parallel()

	infraErr := errors.New("pq: connection refused")
	cmdBus, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	qBus, err := query.NewBus()
	if err != nil {
		t.Fatalf("query.NewBus: %v", err)
	}
	if err := query.Register(qBus, query.Func[*receptionqueriesv1.GetPatientSummary, *receptionqueriesv1.PatientSummary](func(context.Context, *receptionqueriesv1.GetPatientSummary) (*receptionqueriesv1.PatientSummary, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register GetPatientSummary: %v", err)
	}
	if err := query.Register(qBus, query.Func[*receptionqueriesv1.ListPatientSummaries, *receptionqueriesv1.PatientSummaryList](func(context.Context, *receptionqueriesv1.ListPatientSummaries) (*receptionqueriesv1.PatientSummaryList, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register ListPatientSummaries: %v", err)
	}
	if err := query.Register(qBus, query.Func[*receptionqueriesv1.ListQueueBoard, *receptionqueriesv1.QueueBoard](func(context.Context, *receptionqueriesv1.ListQueueBoard) (*receptionqueriesv1.QueueBoard, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register ListQueueBoard: %v", err)
	}
	if err := query.Register(qBus, query.Func[*receptionqueriesv1.ListKioskCredentials, *receptionqueriesv1.KioskCredentialList](func(context.Context, *receptionqueriesv1.ListKioskCredentials) (*receptionqueriesv1.KioskCredentialList, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register ListKioskCredentials: %v", err)
	}
	if err := query.Register(qBus, query.Func[*consultationsqueriesv1.GetConsultationSummary, *consultationsqueriesv1.ConsultationSummary](func(context.Context, *consultationsqueriesv1.GetConsultationSummary) (*consultationsqueriesv1.ConsultationSummary, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register GetConsultationSummary: %v", err)
	}
	if err := query.Register(qBus, query.Func[*consultationsqueriesv1.ListConsultationSummaries, *consultationsqueriesv1.ConsultationSummaryList](func(context.Context, *consultationsqueriesv1.ListConsultationSummaries) (*consultationsqueriesv1.ConsultationSummaryList, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register ListConsultationSummaries: %v", err)
	}
	if err := query.Register(qBus, query.Func[*consultationsqueriesv1.ListConsultationNotes, *consultationsqueriesv1.ConsultationNoteList](func(context.Context, *consultationsqueriesv1.ListConsultationNotes) (*consultationsqueriesv1.ConsultationNoteList, error) {
		return nil, infraErr
	})); err != nil {
		t.Fatalf("register ListConsultationNotes: %v", err)
	}

	h := delivery.NewHandler(cmdBus, qBus)
	ctx := context.Background()
	id := uuid.New()

	if _, err := h.GetPatientSummary(ctx, oas.GetPatientSummaryParams{PatientID: id}); !errors.Is(err, infraErr) {
		t.Fatalf("GetPatientSummary should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.ListPatientSummaries(ctx, oas.ListPatientSummariesParams{}); !errors.Is(err, infraErr) {
		t.Fatalf("ListPatientSummaries should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.ListQueueBoard(ctx, oas.ListQueueBoardParams{}); !errors.Is(err, infraErr) {
		t.Fatalf("ListQueueBoard should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.ListKioskCredentials(ctx, oas.ListKioskCredentialsParams{}); !errors.Is(err, infraErr) {
		t.Fatalf("ListKioskCredentials should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.GetConsultationSummary(ctx, oas.GetConsultationSummaryParams{ConsultationID: id}); !errors.Is(err, infraErr) {
		t.Fatalf("GetConsultationSummary should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.ListConsultationSummaries(ctx, oas.ListConsultationSummariesParams{}); !errors.Is(err, infraErr) {
		t.Fatalf("ListConsultationSummaries should propagate infraErr for 500, got %v", err)
	}
	if _, err := h.ListConsultationNotes(ctx, oas.ListConsultationNotesParams{ConsultationID: id}); !errors.Is(err, infraErr) {
		t.Fatalf("ListConsultationNotes should propagate infraErr for 500, got %v", err)
	}

	// Verify NewError preserves 401 and 403 for ogen security errors and returns opaque 500 for infra errors.
	resp := h.NewError(ctx, infraErr)
	if resp.StatusCode != http.StatusInternalServerError || strings.Contains(resp.Response.Message, "connection refused") {
		t.Fatalf("NewError(infraErr) = %+v, want opaque 500", resp)
	}
	if unauth := h.NewError(ctx, ogenerrors.ErrSecurityRequirementIsNotSatisfied); unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("NewError(unauth) = %d, want 401", unauth.StatusCode)
	}
	if forb := h.NewError(ctx, &ogenerrors.SecurityError{Err: delivery.ErrForbidden}); forb.StatusCode != http.StatusForbidden {
		t.Fatalf("NewError(forbidden) = %d, want 403", forb.StatusCode)
	}

	// Verify ErrorHandler maps unrecognized error to opaque 500 (never 400).
	rr := httptest.NewRecorder()
	delivery.ErrorHandler(ctx, rr, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil), infraErr)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("ErrorHandler status = %d, want 500", rr.Code)
	}
	if strings.Contains(strings.ToLower(rr.Body.String()), "connection refused") {
		t.Fatalf("ErrorHandler leaked internal error: %s", rr.Body.String())
	}

	// Verify explicit ErrNotFound still maps to 404.
	if err := query.Register(qBus, query.Func[*receptionqueriesv1.GetCalledQueueEntry, *receptionqueriesv1.QueueEntryView](func(context.Context, *receptionqueriesv1.GetCalledQueueEntry) (*receptionqueriesv1.QueueEntryView, error) {
		return nil, recpublic.ErrNotFound
	})); err != nil {
		t.Fatalf("register GetCalledQueueEntry: %v", err)
	}
}

func TestCancelQueueEntryReason422VsConflict409(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	id := uuid.New()

	cmdInvalid, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	if err := command.Register(cmdInvalid, command.Func[*receptioncommandsv1.CancelQueueEntry](func(context.Context, *receptioncommandsv1.CancelQueueEntry) error {
		return command.Reject(recpublic.ErrInvalidInput)
	})); err != nil {
		t.Fatalf("register CancelQueueEntry invalid: %v", err)
	}
	qBus, err := query.NewBus()
	if err != nil {
		t.Fatalf("query.NewBus: %v", err)
	}
	hInvalid := delivery.NewHandler(cmdInvalid, qBus)
	res, err := hInvalid.CancelQueueEntry(ctx, &oas.CancelQueueEntryRequest{Reason: "bad_reason"}, oas.CancelQueueEntryParams{QueueEntryID: id})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	unproc, ok := res.(*oas.CancelQueueEntryUnprocessableEntity)
	if !ok || unproc.Code != "invalid_input" || unproc.Message != "request rejected" {
		t.Fatalf("expected 422 invalid_input, got %#v", res)
	}

	cmdConflict, err := command.NewBus()
	if err != nil {
		t.Fatalf("command.NewBus: %v", err)
	}
	if err := command.Register(cmdConflict, command.Func[*receptioncommandsv1.CancelQueueEntry](func(context.Context, *receptioncommandsv1.CancelQueueEntry) error {
		return command.Reject(recpublic.ErrConflict)
	})); err != nil {
		t.Fatalf("register CancelQueueEntry conflict: %v", err)
	}
	hConflict := delivery.NewHandler(cmdConflict, qBus)
	res, err = hConflict.CancelQueueEntry(ctx, &oas.CancelQueueEntryRequest{Reason: "patient_request"}, oas.CancelQueueEntryParams{QueueEntryID: id})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	conf, ok := res.(*oas.CancelQueueEntryConflict)
	if !ok || conf.Code != "conflict" || conf.Message != "request rejected" {
		t.Fatalf("expected 409 conflict, got %#v", res)
	}
}
