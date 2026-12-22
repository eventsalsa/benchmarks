package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
	deliveryhttp "clinic-queue/backend/internal/delivery/http"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

var testClockTime = time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC)

const (
	receptionistToken = "test-receptionist-token"
	clinicianToken    = "test-clinician-token"
	adminToken        = "test-admin-token"
)

type stubBuses struct {
	mu sync.Mutex

	dispatched []any
	cmdErr     error

	patientSummary    receptionqueries.PatientSummary
	patientSummaryErr error
	patientQuery      *receptionqueries.GetPatientSummary

	queueEntries      []receptionqueries.QueueEntrySummary
	queueEntriesErr   error
	queueEntriesQuery *receptionqueries.ListQueueEntries

	consultationSummary    consultationqueries.ConsultationSummary
	consultationSummaryErr error
	consultationQuery      *consultationqueries.GetConsultationSummary

	followUpResult consultationqueries.FollowUp
	followUpErr    error
	followUpQuery  *consultationqueries.GetFollowUp
}

func newStubBuses() *stubBuses {
	return &stubBuses{}
}

func (s *stubBuses) recordCommand(cmd any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dispatched = append(s.dispatched, cmd)
	return s.cmdErr
}

func (s *stubBuses) commandCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.dispatched)
}

func (s *stubBuses) lastCommand() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.dispatched) == 0 {
		return nil
	}
	return s.dispatched[len(s.dispatched)-1]
}

func (s *stubBuses) setCommandError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cmdErr = err
}

type recordingCommandHandler[C any] struct {
	stub *stubBuses
}

func (h *recordingCommandHandler[C]) Handle(_ context.Context, cmd C) error {
	return h.stub.recordCommand(cmd)
}

type stubPatientSummaryHandler struct {
	stub *stubBuses
}

func (h *stubPatientSummaryHandler) Handle(_ context.Context, q receptionqueries.GetPatientSummary) (receptionqueries.PatientSummary, error) {
	h.stub.mu.Lock()
	defer h.stub.mu.Unlock()
	copied := q
	h.stub.patientQuery = &copied
	return h.stub.patientSummary, h.stub.patientSummaryErr
}

type stubListQueueEntriesHandler struct {
	stub *stubBuses
}

func (h *stubListQueueEntriesHandler) Handle(_ context.Context, q receptionqueries.ListQueueEntries) ([]receptionqueries.QueueEntrySummary, error) {
	h.stub.mu.Lock()
	defer h.stub.mu.Unlock()
	copied := q
	h.stub.queueEntriesQuery = &copied
	return h.stub.queueEntries, h.stub.queueEntriesErr
}

type stubConsultationSummaryHandler struct {
	stub *stubBuses
}

func (h *stubConsultationSummaryHandler) Handle(_ context.Context, q consultationqueries.GetConsultationSummary) (consultationqueries.ConsultationSummary, error) {
	h.stub.mu.Lock()
	defer h.stub.mu.Unlock()
	copied := q
	h.stub.consultationQuery = &copied
	return h.stub.consultationSummary, h.stub.consultationSummaryErr
}

type stubGetFollowUpHandler struct {
	stub *stubBuses
}

func (h *stubGetFollowUpHandler) Handle(_ context.Context, q consultationqueries.GetFollowUp) (consultationqueries.FollowUp, error) {
	h.stub.mu.Lock()
	defer h.stub.mu.Unlock()
	copied := q
	h.stub.followUpQuery = &copied
	return h.stub.followUpResult, h.stub.followUpErr
}

func registerCommandHandlers(bus *command.Bus, stub *stubBuses) {
	registerFor[receptioncommands.RegisterPatient](bus, stub)
	registerFor[receptioncommands.UpdatePatientContact](bus, stub)
	registerFor[receptioncommands.ErasePatient](bus, stub)
	registerFor[receptioncommands.CheckInPatient](bus, stub)
	registerFor[receptioncommands.CallNextPatient](bus, stub)
	registerFor[receptioncommands.CancelCheckIn](bus, stub)
	registerFor[receptioncommands.MarkNoShow](bus, stub)
	registerFor[receptioncommands.IssueKioskToken](bus, stub)
	registerFor[receptioncommands.RotateKioskToken](bus, stub)
	registerFor[receptioncommands.PurgeKioskToken](bus, stub)
	registerFor[consultationcommands.StartConsultation](bus, stub)
	registerFor[consultationcommands.RecordClinicalNote](bus, stub)
	registerFor[consultationcommands.CompleteConsultation](bus, stub)
	registerFor[consultationcommands.ErasePatientRecords](bus, stub)
	registerFor[consultationcommands.ScheduleFollowUp](bus, stub)
}

func registerFor[C any](bus *command.Bus, stub *stubBuses) {
	command.MustRegister[C](bus, &recordingCommandHandler[C]{stub: stub})
}

func newTestServer(t *testing.T, stub *stubBuses) *httptest.Server {
	t.Helper()
	commandBus, err := command.NewBus()
	if err != nil {
		t.Fatalf("new command bus: %v", err)
	}
	registerCommandHandlers(commandBus, stub)

	queryBus, err := query.NewBus()
	if err != nil {
		t.Fatalf("new query bus: %v", err)
	}
	query.MustRegister[receptionqueries.GetPatientSummary, receptionqueries.PatientSummary](queryBus, &stubPatientSummaryHandler{stub: stub})
	query.MustRegister[receptionqueries.ListQueueEntries, []receptionqueries.QueueEntrySummary](queryBus, &stubListQueueEntriesHandler{stub: stub})
	query.MustRegister[consultationqueries.GetConsultationSummary, consultationqueries.ConsultationSummary](queryBus, &stubConsultationSummaryHandler{stub: stub})
	query.MustRegister[consultationqueries.GetFollowUp, consultationqueries.FollowUp](queryBus, &stubGetFollowUpHandler{stub: stub})

	handler := deliveryhttp.NewHandler(commandBus, queryBus, func() time.Time { return testClockTime })
	authenticator := deliveryhttp.NewStaticTokenAuthenticator(map[string]deliveryhttp.Principal{
		receptionistToken: {Subject: "user-receptionist", Roles: []string{"receptionist"}},
		clinicianToken:    {Subject: "user-clinician", Roles: []string{"clinician"}},
		adminToken:        {Subject: "user-admin", Roles: []string{"admin"}},
	})
	security := &deliveryhttp.SecurityHandler{Authenticator: authenticator}
	server, err := ogenapi.NewServer(handler, security, ogenapi.WithErrorHandler(deliveryhttp.ErrorHandler))
	if err != nil {
		t.Fatalf("new ogen server: %v", err)
	}
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	return httpServer
}

func doRequest(t *testing.T, srv *httptest.Server, method, path, token, body string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp, respBody
}

func assertErrorResponse(t *testing.T, resp *http.Response, body []byte, wantStatus int, wantCode string) {
	t.Helper()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", resp.StatusCode, wantStatus, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", ct)
	}
	var decoded ogenapi.ErrorResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode error response: %v; body=%s", err, body)
	}
	if decoded.Code != wantCode {
		t.Fatalf("error code = %q, want %q; body=%s", decoded.Code, wantCode, body)
	}
}
