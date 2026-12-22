package http_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"eventsalsa.dev/cqrs/command"

	consultationpublic "clinic-queue/backend/internal/component/consultation/public"
	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	receptionpublic "clinic-queue/backend/internal/component/reception/public"
	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func TestCommandEndpointsDispatchPublicCommands(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		token     string
		body      string
		assertCmd func(t *testing.T, cmd any)
	}{
		{
			name:   "register patient",
			method: http.MethodPost,
			path:   "/patients",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1","full_name":"Ada Lovelace","contact_info":"ada@example.com"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.RegisterPatient)
				if !ok {
					t.Fatalf("command type = %T", cmd)
				}
				if got.PatientID != "pat-1" || got.FullName != "Ada Lovelace" || got.ContactInfo != "ada@example.com" || !got.RegisteredAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %+v", got)
				}
			},
		},
		{
			name:   "update patient contact",
			method: http.MethodPatch,
			path:   "/patients/pat-1/contact",
			token:  receptionistToken,
			body:   `{"contact_info":"new@example.com"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.UpdatePatientContact)
				if !ok || got.PatientID != "pat-1" || got.ContactInfo != "new@example.com" || !got.UpdatedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "erase patient",
			method: http.MethodDelete,
			path:   "/patients/pat-1",
			token:  adminToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.ErasePatient)
				if !ok || got.PatientID != "pat-1" || !got.ErasedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "check in patient",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/check-in",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1","display_name":"Ada","reason":"Fever"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.CheckInPatient)
				if !ok || got.QueueEntryID != "qe-1" || got.PatientID != "pat-1" || got.DisplayName != "Ada" || got.Reason != "Fever" || !got.CheckedInAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "call next patient",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/call",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1","room":"Room 1","display_name":"Ada"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.CallNextPatient)
				if !ok || got.QueueEntryID != "qe-1" || got.PatientID != "pat-1" || got.Room != "Room 1" || got.DisplayName != "Ada" || !got.CalledAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "cancel check-in",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/cancel",
			token:  receptionistToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.CancelCheckIn)
				if !ok || got.QueueEntryID != "qe-1" || !got.CancelledAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "mark no-show",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/no-show",
			token:  receptionistToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.MarkNoShow)
				if !ok || got.QueueEntryID != "qe-1" || !got.MarkedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "issue kiosk token",
			method: http.MethodPost,
			path:   "/kiosk-tokens/kiosk-1",
			token:  adminToken,
			body:   `{"token":"kiosk-secret"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.IssueKioskToken)
				if !ok || got.KioskID != "kiosk-1" || got.Token != "kiosk-secret" || !got.IssuedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "rotate kiosk token",
			method: http.MethodPost,
			path:   "/kiosk-tokens/kiosk-1/rotate",
			token:  adminToken,
			body:   `{"token":"kiosk-secret-2"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.RotateKioskToken)
				if !ok || got.KioskID != "kiosk-1" || got.Token != "kiosk-secret-2" || !got.RotatedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "purge kiosk token",
			method: http.MethodDelete,
			path:   "/kiosk-tokens/kiosk-1",
			token:  adminToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(receptioncommands.PurgeKioskToken)
				if !ok || got.KioskID != "kiosk-1" || !got.PurgedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "start consultation",
			method: http.MethodPost,
			path:   "/consultations",
			token:  clinicianToken,
			body:   `{"consultation_id":"cons-1","patient_id":"pat-1","room":"Room 1","patient_display_name":"Ada"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(consultationcommands.StartConsultation)
				if !ok || got.ConsultationID != "cons-1" || got.PatientID != "pat-1" || got.Room != "Room 1" || got.PatientDisplayName != "Ada" || !got.StartedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "record clinical note",
			method: http.MethodPost,
			path:   "/consultations/cons-1/notes",
			token:  clinicianToken,
			body:   `{"patient_id":"pat-1","note_text":"stable"}`,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(consultationcommands.RecordClinicalNote)
				if !ok || got.ConsultationID != "cons-1" || got.PatientID != "pat-1" || got.NoteText != "stable" || !got.RecordedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "complete consultation",
			method: http.MethodPost,
			path:   "/consultations/cons-1/complete",
			token:  clinicianToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(consultationcommands.CompleteConsultation)
				if !ok || got.ConsultationID != "cons-1" || !got.CompletedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
		{
			name:   "erase patient records",
			method: http.MethodDelete,
			path:   "/consultations/patients/pat-1",
			token:  adminToken,
			assertCmd: func(t *testing.T, cmd any) {
				got, ok := cmd.(consultationcommands.ErasePatientRecords)
				if !ok || got.PatientID != "pat-1" || !got.ErasedAt.Equal(testClockTime) {
					t.Fatalf("unexpected command: %#v", cmd)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("status = %d, want 204; body=%s", resp.StatusCode, body)
			}
			if len(body) != 0 {
				t.Fatalf("expected empty body, got %q", body)
			}
			if stub.commandCount() != 1 {
				t.Fatalf("dispatched %d commands, want 1", stub.commandCount())
			}
			tc.assertCmd(t, stub.lastCommand())
		})
	}
}

func TestQueryEndpointsReturnReadModels(t *testing.T) {
	t.Run("patient summary", func(t *testing.T) {
		stub := newStubBuses()
		stub.patientSummary = receptionqueries.PatientSummary{
			PatientID:   "pat-1",
			FullName:    "Ada Lovelace",
			ContactInfo: "ada@example.com",
		}
		srv := newTestServer(t, stub)
		resp, body := doRequest(t, srv, http.MethodGet, "/patients/pat-1", receptionistToken, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", resp.StatusCode, body)
		}
		var got ogenapi.PatientSummary
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.PatientID != "pat-1" || got.FullName != "Ada Lovelace" || got.ContactInfo != "ada@example.com" || got.Erased {
			t.Fatalf("unexpected response: %+v", got)
		}
		if stub.patientQuery == nil || stub.patientQuery.PatientID != "pat-1" {
			t.Fatalf("unexpected query: %+v", stub.patientQuery)
		}
	})

	t.Run("queue entries", func(t *testing.T) {
		stub := newStubBuses()
		stub.queueEntries = []receptionqueries.QueueEntrySummary{{
			QueueEntryID: "qe-1",
			PatientID:    "pat-1",
			DisplayName:  "Ada",
			Reason:       "Fever",
			Room:         "Room 1",
			Status:       "called",
		}}
		srv := newTestServer(t, stub)
		resp, body := doRequest(t, srv, http.MethodGet, "/queue?patient_id=pat-1", receptionistToken, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", resp.StatusCode, body)
		}
		var got ogenapi.QueueEntryList
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(got.Items) != 1 || got.Items[0].QueueEntryID != "qe-1" || got.Items[0].Status != "called" {
			t.Fatalf("unexpected response: %+v", got)
		}
		if stub.queueEntriesQuery == nil || stub.queueEntriesQuery.PatientID != "pat-1" {
			t.Fatalf("unexpected query: %+v", stub.queueEntriesQuery)
		}
	})

	t.Run("consultation summary", func(t *testing.T) {
		stub := newStubBuses()
		stub.consultationSummary = consultationqueries.ConsultationSummary{
			ConsultationID:     "cons-1",
			PatientID:          "pat-1",
			Room:               "Room 1",
			PatientDisplayName: "Ada",
			Notes:              []string{"stable"},
			Completed:          true,
		}
		srv := newTestServer(t, stub)
		resp, body := doRequest(t, srv, http.MethodGet, "/consultations/cons-1", clinicianToken, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", resp.StatusCode, body)
		}
		var got ogenapi.ConsultationSummary
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if got.ConsultationID != "cons-1" || len(got.Notes) != 1 || !got.Completed || got.Erased {
			t.Fatalf("unexpected response: %+v", got)
		}
		if stub.consultationQuery == nil || stub.consultationQuery.ConsultationID != "cons-1" {
			t.Fatalf("unexpected query: %+v", stub.consultationQuery)
		}
	})
}

func TestValidationErrorsReturn400(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
	}{
		{
			name:   "missing register fields",
			method: http.MethodPost,
			path:   "/patients",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1"}`,
		},
		{
			name:   "malformed json",
			method: http.MethodPost,
			path:   "/patients",
			token:  receptionistToken,
			body:   `{`,
		},
		{
			name:   "missing check-in fields",
			method: http.MethodPost,
			path:   "/queue-entries/qe-1/check-in",
			token:  receptionistToken,
			body:   `{"patient_id":"pat-1"}`,
		},
		{
			name:   "missing consultation fields",
			method: http.MethodPost,
			path:   "/consultations",
			token:  clinicianToken,
			body:   `{"consultation_id":"cons-1"}`,
		},
		{
			name:   "missing note fields",
			method: http.MethodPost,
			path:   "/consultations/cons-1/notes",
			token:  clinicianToken,
			body:   `{"patient_id":"pat-1"}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			assertErrorResponse(t, resp, body, http.StatusBadRequest, "validation_error")
			if stub.commandCount() != 0 {
				t.Fatalf("invalid request dispatched %d commands", stub.commandCount())
			}
		})
	}
}

func TestErrorMappingStatusCodes(t *testing.T) {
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
			name:       "patient not found",
			setup:      func(stub *stubBuses) { stub.patientSummaryErr = receptionpublic.ErrPatientNotFound },
			method:     http.MethodGet,
			path:       "/patients/missing",
			token:      receptionistToken,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "queue entry not found",
			setup:      func(stub *stubBuses) { stub.setCommandError(receptionpublic.ErrQueueEntryNotFound) },
			method:     http.MethodPost,
			path:       "/queue-entries/missing/check-in",
			token:      receptionistToken,
			body:       `{"patient_id":"pat-1","display_name":"Ada"}`,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "consultation not found",
			setup:      func(stub *stubBuses) { stub.consultationSummaryErr = consultationpublic.ErrConsultationNotFound },
			method:     http.MethodGet,
			path:       "/consultations/missing",
			token:      clinicianToken,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "queue entry not active conflict",
			setup:      func(stub *stubBuses) { stub.setCommandError(receptionpublic.ErrQueueEntryNotActive) },
			method:     http.MethodPost,
			path:       "/queue-entries/qe-1/call",
			token:      receptionistToken,
			body:       `{"patient_id":"pat-1","room":"Room 1","display_name":"Ada"}`,
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "consultation completed conflict",
			setup:      func(stub *stubBuses) { stub.setCommandError(consultationpublic.ErrConsultationCompleted) },
			method:     http.MethodPost,
			path:       "/consultations/cons-1/notes",
			token:      clinicianToken,
			body:       `{"patient_id":"pat-1","note_text":"note"}`,
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "generic command rejection conflict",
			setup:      func(stub *stubBuses) { stub.setCommandError(command.Reject(errors.New("rejected"))) },
			method:     http.MethodPost,
			path:       "/queue-entries/qe-1/cancel",
			token:      receptionistToken,
			wantStatus: http.StatusConflict,
			wantCode:   "conflict",
		},
		{
			name:       "patient erased gone on summary",
			setup:      func(stub *stubBuses) { stub.patientSummaryErr = receptionpublic.ErrPatientErased },
			method:     http.MethodGet,
			path:       "/patients/pat-1",
			token:      receptionistToken,
			wantStatus: http.StatusGone,
			wantCode:   "gone",
		},
		{
			name:       "patient erased gone on write",
			setup:      func(stub *stubBuses) { stub.setCommandError(receptionpublic.ErrPatientErased) },
			method:     http.MethodPost,
			path:       "/queue-entries/qe-1/check-in",
			token:      receptionistToken,
			body:       `{"patient_id":"pat-1","display_name":"Ada"}`,
			wantStatus: http.StatusGone,
			wantCode:   "gone",
		},
		{
			name:       "consultation patient erased gone",
			setup:      func(stub *stubBuses) { stub.setCommandError(consultationpublic.ErrPatientErased) },
			method:     http.MethodPost,
			path:       "/consultations/cons-1/notes",
			token:      clinicianToken,
			body:       `{"patient_id":"pat-1","note_text":"note"}`,
			wantStatus: http.StatusGone,
			wantCode:   "gone",
		},
		{
			name:       "unexpected failure masked as 500",
			setup:      func(stub *stubBuses) { stub.setCommandError(errors.New("database is on fire")) },
			method:     http.MethodPost,
			path:       "/patients",
			token:      receptionistToken,
			body:       `{"patient_id":"pat-1","full_name":"Ada","contact_info":"ada@example.com"}`,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubBuses()
			tc.setup(stub)
			srv := newTestServer(t, stub)
			resp, body := doRequest(t, srv, tc.method, tc.path, tc.token, tc.body)
			assertErrorResponse(t, resp, body, tc.wantStatus, tc.wantCode)
			if tc.wantStatus == http.StatusInternalServerError {
				if string(body) == "" || json.Valid(body) == false {
					t.Fatalf("expected JSON error body")
				}
				var decoded ogenapi.ErrorResponse
				if err := json.Unmarshal(body, &decoded); err != nil {
					t.Fatalf("decode error response: %v", err)
				}
				if decoded.Message != "internal server error" {
					t.Fatalf("internal error leaked details: %q", decoded.Message)
				}
			}
		})
	}
}
