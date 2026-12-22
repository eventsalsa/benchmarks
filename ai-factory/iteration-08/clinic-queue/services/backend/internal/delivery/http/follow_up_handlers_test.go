package http_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"eventsalsa.dev/cqrs/command"

	consultationpublic "clinic-queue/backend/internal/component/consultation/public"
	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

const validScheduleFollowUpBody = `{"follow_up_id":"fu-1","patient_id":"pat-1","consultation_id":"cons-1","reason":"Review labs","scheduled_for":"2026-06-10T09:00:00Z"}`

func TestScheduleFollowUpEndpointDispatchesCommand(t *testing.T) {
	stub := newStubBuses()
	srv := newTestServer(t, stub)
	resp, body := doRequest(t, srv, http.MethodPost, "/follow-ups", clinicianToken, validScheduleFollowUpBody)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", resp.StatusCode, body)
	}
	if len(body) != 0 {
		t.Fatalf("expected empty body, got %q", body)
	}
	if stub.commandCount() != 1 {
		t.Fatalf("dispatched %d commands, want 1", stub.commandCount())
	}
	got, ok := stub.lastCommand().(consultationcommands.ScheduleFollowUp)
	if !ok {
		t.Fatalf("command type = %T", stub.lastCommand())
	}
	wantScheduledFor := time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)
	if got.FollowUpID != "fu-1" || got.PatientID != "pat-1" || got.ConsultationID != "cons-1" ||
		got.Reason != "Review labs" || !got.ScheduledFor.Equal(wantScheduledFor) || !got.ScheduledAt.Equal(testClockTime) {
		t.Fatalf("unexpected command: %+v", got)
	}
}

func TestGetFollowUpEndpointExecutesQuery(t *testing.T) {
	stub := newStubBuses()
	scheduledFor := time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)
	scheduledAt := time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC)
	stub.followUpResult = consultationqueries.FollowUp{
		FollowUpID:     "fu-1",
		PatientID:      "pat-1",
		ConsultationID: "cons-1",
		Reason:         "Review labs",
		ScheduledFor:   scheduledFor,
		ScheduledAt:    scheduledAt,
		Status:         "scheduled",
	}
	srv := newTestServer(t, stub)
	resp, body := doRequest(t, srv, http.MethodGet, "/follow-ups/fu-1", clinicianToken, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", resp.StatusCode, body)
	}
	if stub.followUpQuery == nil || stub.followUpQuery.FollowUpID != "fu-1" {
		t.Fatalf("unexpected query: %+v", stub.followUpQuery)
	}
	var got ogenapi.FollowUp
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, body)
	}
	if got.FollowUpID != "fu-1" || got.PatientID != "pat-1" || got.ConsultationID != "cons-1" ||
		got.Reason != "Review labs" || !got.ScheduledFor.Equal(scheduledFor) ||
		!got.ScheduledAt.Equal(scheduledAt) || got.Status != "scheduled" {
		t.Fatalf("unexpected follow-up response: %+v", got)
	}
}

func TestFollowUpEndpointsAuthAndErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(stub *stubBuses)
		method     string
		path       string
		token      string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "schedule missing token unauthorized",
			method:     http.MethodPost,
			path:       "/follow-ups",
			body:       validScheduleFollowUpBody,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "unauthorized",
		},
		{
			name:       "get missing token unauthorized",
			method:     http.MethodGet,
			path:       "/follow-ups/fu-1",
			wantStatus: http.StatusUnauthorized,
			wantCode:   "unauthorized",
		},
		{
			name:       "receptionist cannot schedule follow-up",
			method:     http.MethodPost,
			path:       "/follow-ups",
			token:      receptionistToken,
			body:       validScheduleFollowUpBody,
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "receptionist cannot read follow-up",
			method:     http.MethodGet,
			path:       "/follow-ups/fu-1",
			token:      receptionistToken,
			wantStatus: http.StatusForbidden,
			wantCode:   "forbidden",
		},
		{
			name:       "schedule missing patient key not found",
			setup:      func(stub *stubBuses) { stub.setCommandError(consultationpublic.ErrPatientNotFound) },
			method:     http.MethodPost,
			path:       "/follow-ups",
			token:      clinicianToken,
			body:       validScheduleFollowUpBody,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "schedule erased patient gone",
			setup:      func(stub *stubBuses) { stub.setCommandError(consultationpublic.ErrPatientErased) },
			method:     http.MethodPost,
			path:       "/follow-ups",
			token:      clinicianToken,
			body:       validScheduleFollowUpBody,
			wantStatus: http.StatusGone,
			wantCode:   "gone",
		},
		{
			name:       "schedule command rejection conflict",
			setup:      func(stub *stubBuses) { stub.setCommandError(command.Reject(errors.New("rejected"))) },
			method:     http.MethodPost,
			path:       "/follow-ups",
			token:      clinicianToken,
			body:       validScheduleFollowUpBody,
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "get follow-up not found",
			setup:      func(stub *stubBuses) { stub.followUpErr = consultationpublic.ErrFollowUpNotFound },
			method:     http.MethodGet,
			path:       "/follow-ups/missing",
			token:      clinicianToken,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "schedule validation error",
			method:     http.MethodPost,
			path:       "/follow-ups",
			token:      clinicianToken,
			body:       `{"follow_up_id":"fu-1"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_error",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			if tc.setup != nil {
				tc.setup(stub)
			}
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			assertErrorResponse(t, resp, body, tc.wantStatus, tc.wantCode)
		})
	}
}
