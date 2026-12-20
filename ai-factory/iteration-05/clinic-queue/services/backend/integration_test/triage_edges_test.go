//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	triagepersistence "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/persistence"
	triageprojections "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/projections"
)

func TestTriagedQueueProjectionUpdate(t *testing.T) {
	ticketID := newID(t, "ticket-proj")
	patientID := newID(t, "patient-proj")
	assessedAt := time.Now().UTC().Truncate(time.Microsecond)

	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Barbara Liskov",
			"contact_phone": "+1-555-0130",
			"complaint":     "Dizziness",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}

	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "critical",
			"heart_rate_bpm":  122,
			"temperature_c10": 401,
			"assessed_by":     "nurse-7",
			"assessed_at":     assessedAt.Format(time.RFC3339Nano),
		},
		role:  "Nurse",
		actor: "nurse-7",
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}

	queueRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/queue",
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if queueRec.Code != http.StatusOK {
		t.Fatalf("queue status = %d, want 200, body = %s", queueRec.Code, queueRec.Body.String())
	}
	var queue []map[string]any
	if err := json.Unmarshal(queueRec.Body.Bytes(), &queue); err != nil {
		t.Fatalf("decode queue: %v", err)
	}
	var item map[string]any
	for _, candidate := range queue {
		if candidate["ticket_id"] == ticketID {
			item = candidate
			break
		}
	}
	if item == nil {
		t.Fatalf("ticket %q missing from triage queue", ticketID)
	}
	if item["status"] != "triaged" {
		t.Fatalf("queue status = %v, want triaged", item["status"])
	}
	if item["priority"] != "critical" {
		t.Fatalf("queue priority = %v, want critical", item["priority"])
	}
	if item["heart_rate_bpm"] != float64(122) || item["temperature_c10"] != float64(401) {
		t.Fatalf("queue vitals = (%v, %v), want (122, 401)", item["heart_rate_bpm"], item["temperature_c10"])
	}
	if item["assessed_by"] != "nurse-7" {
		t.Fatalf("queue assessed_by = %v, want nurse-7", item["assessed_by"])
	}
	assessedText, ok := item["assessed_at"].(string)
	if !ok {
		t.Fatalf("queue assessed_at = %v, want timestamp string", item["assessed_at"])
	}
	parsed, err := time.Parse(time.RFC3339Nano, assessedText)
	if err != nil {
		t.Fatalf("parse queue assessed_at: %v", err)
	}
	if !parsed.Equal(assessedAt) {
		t.Fatalf("queue assessed_at = %v, want %v", parsed, assessedAt)
	}

	ticketRec := doRequest(t, requestSpec{
		method: http.MethodGet,
		path:   "/triage/tickets/" + ticketID,
		role:   "Physician",
		actor:  "physician-1",
	})
	if ticketRec.Code != http.StatusOK {
		t.Fatalf("ticket status = %d, want 200, body = %s", ticketRec.Code, ticketRec.Body.String())
	}
	var view map[string]any
	if err := json.Unmarshal(ticketRec.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode ticket: %v", err)
	}
	if view["status"] != "triaged" || view["priority"] != "critical" {
		t.Fatalf("ticket view = %v", view)
	}
	if view["contact_phone"] != "+1-555-0130" || view["contact_erased"] != false {
		t.Fatalf("ticket contact fields = phone %v erased %v", view["contact_phone"], view["contact_erased"])
	}
}

func TestDuplicateCheckInConflictAndRepeatAssess(t *testing.T) {
	ticketID := newID(t, "ticket-conflict")
	patientID := newID(t, "patient-conflict")
	base := map[string]any{
		"ticket_id":     ticketID,
		"patient_id":    patientID,
		"patient_name":  "Tim Berners-Lee",
		"contact_phone": "+1-555-0140",
		"complaint":     "Cough",
		"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
	}

	first := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   base,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if first.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", first.Code, first.Body.String())
	}

	different := map[string]any{}
	for k, v := range base {
		different[k] = v
	}
	different["complaint"] = "Fever"
	dup := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body:   different,
		role:   "Receptionist",
		actor:  "receptionist-1",
	})
	if dup.Code != http.StatusConflict {
		t.Fatalf("differing duplicate check-in status = %d, want 409, body = %s", dup.Code, dup.Body.String())
	}

	assessBody := map[string]any{
		"priority":        "standard",
		"heart_rate_bpm":  84,
		"temperature_c10": 372,
		"assessed_by":     "nurse-1",
		"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
	}
	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body:   assessBody,
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}

	repeatAssess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body:   assessBody,
		role:   "Nurse",
		actor:  "nurse-1",
	})
	if repeatAssess.Code != http.StatusConflict {
		t.Fatalf("repeat assess status = %d, want 409, body = %s", repeatAssess.Code, repeatAssess.Body.String())
	}
	if got := countStreamEvents(t, "triage_ticket", ticketID); got != 2 {
		t.Fatalf("triage events = %d, want 2", got)
	}
}

func TestStrictJSONDecodingProbes(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	checkInBody := map[string]any{
		"ticket_id":     newID(t, "ticket-json"),
		"patient_id":    newID(t, "patient-json"),
		"patient_name":  "Donald Knuth",
		"contact_phone": "+1-555-0150",
		"complaint":     "Knee pain",
		"checked_in_at": now,
	}
	validBytes, err := json.Marshal(checkInBody)
	if err != nil {
		t.Fatalf("marshal check-in body: %v", err)
	}

	t.Run("empty body", func(t *testing.T) {
		rec := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			role:   "Receptionist",
			actor:  "receptionist-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("empty body status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		body := make(map[string]any, len(checkInBody)+1)
		for k, v := range checkInBody {
			body[k] = v
		}
		body["unexpected_field"] = "nope"
		rec := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			body:   body,
			role:   "Receptionist",
			actor:  "receptionist-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown field status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("trailing JSON value", func(t *testing.T) {
		rec := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			body:   string(validBytes) + " {}",
			role:   "Receptionist",
			actor:  "receptionist-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("trailing JSON status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("erase unknown field", func(t *testing.T) {
		rec := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets/" + newID(t, "ticket-json-erase") + "/erase-contact",
			body: map[string]any{
				"erased_at":  now,
				"unexpected": true,
			},
			role:  "Receptionist",
			actor: "receptionist-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("erase unknown field status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("hand-over unknown field", func(t *testing.T) {
		rec := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/consultations/" + newID(t, "consultation-json") + "/hand-over",
			body: map[string]any{
				"from_physician_id": "physician-1",
				"to_physician_id":   "physician-2",
				"reason":            "shift change",
				"handed_over_at":    now,
				"unexpected":        true,
			},
			role:  "Physician",
			actor: "physician-1",
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("hand-over unknown field status = %d, want 400, body = %s", rec.Code, rec.Body.String())
		}
	})

	if got := countStreamEvents(t, "triage_ticket", checkInBody["ticket_id"].(string)); got != 0 {
		t.Fatalf("strict JSON failures wrote %d events, want 0", got)
	}
}

func TestAuthMatrixOnNewEndpoints(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	erasePath := "/triage/tickets/" + newID(t, "ticket-authz-erase") + "/erase-contact"
	eraseBody := map[string]any{"erased_at": now}
	handOverPath := "/consultations/" + newID(t, "consultation-authz") + "/hand-over"
	handOverBody := map[string]any{
		"from_physician_id": "physician-1",
		"to_physician_id":   "physician-2",
		"reason":            "shift change",
		"handed_over_at":    now,
	}

	cases := []struct {
		name string
		spec requestSpec
		want int
	}{
		{
			name: "erase missing headers",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody},
			want: http.StatusUnauthorized,
		},
		{
			name: "erase missing actor",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody, role: "Receptionist"},
			want: http.StatusUnauthorized,
		},
		{
			name: "erase unknown role",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody, role: "Admin", actor: "admin-1"},
			want: http.StatusForbidden,
		},
		{
			name: "erase nurse forbidden",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody, role: "Nurse", actor: "nurse-1"},
			want: http.StatusForbidden,
		},
		{
			name: "erase physician forbidden",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody, role: "Physician", actor: "physician-1"},
			want: http.StatusForbidden,
		},
		{
			name: "erase receptionist missing ticket",
			spec: requestSpec{method: http.MethodPost, path: erasePath, body: eraseBody, role: "Receptionist", actor: "receptionist-1"},
			want: http.StatusNotFound,
		},
		{
			name: "hand-over missing headers",
			spec: requestSpec{method: http.MethodPost, path: handOverPath, body: handOverBody},
			want: http.StatusUnauthorized,
		},
		{
			name: "hand-over unknown role",
			spec: requestSpec{method: http.MethodPost, path: handOverPath, body: handOverBody, role: "Admin", actor: "admin-1"},
			want: http.StatusForbidden,
		},
		{
			name: "hand-over receptionist forbidden",
			spec: requestSpec{method: http.MethodPost, path: handOverPath, body: handOverBody, role: "Receptionist", actor: "receptionist-1"},
			want: http.StatusForbidden,
		},
		{
			name: "hand-over nurse forbidden",
			spec: requestSpec{method: http.MethodPost, path: handOverPath, body: handOverBody, role: "Nurse", actor: "nurse-1"},
			want: http.StatusForbidden,
		},
		{
			name: "hand-over physician missing consultation",
			spec: requestSpec{method: http.MethodPost, path: handOverPath, body: handOverBody, role: "Physician", actor: "physician-1"},
			want: http.StatusNotFound,
		},
		{
			name: "queue unknown role",
			spec: requestSpec{method: http.MethodGet, path: "/triage/queue", role: "Admin", actor: "admin-1"},
			want: http.StatusForbidden,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doRequest(t, tc.spec)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestHTTPVitalsBoundaries(t *testing.T) {
	cases := []struct {
		name     string
		priority string
		hr       int64
		temp     int64
		want     int
	}{
		{name: "heart rate below min", priority: "urgent", hr: 29, temp: 380, want: http.StatusUnprocessableEntity},
		{name: "heart rate min boundary", priority: "urgent", hr: 30, temp: 380, want: http.StatusOK},
		{name: "heart rate max boundary", priority: "urgent", hr: 250, temp: 380, want: http.StatusOK},
		{name: "heart rate above max", priority: "urgent", hr: 251, temp: 380, want: http.StatusUnprocessableEntity},
		{name: "temp below min", priority: "urgent", hr: 100, temp: 319, want: http.StatusUnprocessableEntity},
		{name: "temp min boundary", priority: "urgent", hr: 100, temp: 320, want: http.StatusOK},
		{name: "temp max boundary", priority: "urgent", hr: 100, temp: 440, want: http.StatusOK},
		{name: "temp above max", priority: "urgent", hr: 100, temp: 441, want: http.StatusUnprocessableEntity},
		{name: "critical priority accepted", priority: "critical", hr: 120, temp: 385, want: http.StatusOK},
		{name: "standard priority accepted", priority: "standard", hr: 80, temp: 370, want: http.StatusOK},
		{name: "invalid priority", priority: "high", hr: 100, temp: 380, want: http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ticketID := newID(t, "ticket-vitals")
			checkIn := doRequest(t, requestSpec{
				method: http.MethodPost,
				path:   "/triage/tickets",
				body: map[string]any{
					"ticket_id":     ticketID,
					"patient_id":    newID(t, "patient-vitals"),
					"patient_name":  "Edsger Dijkstra",
					"contact_phone": "+1-555-0160",
					"complaint":     "Fatigue",
					"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
				},
				role:  "Receptionist",
				actor: "receptionist-1",
			})
			if checkIn.Code != http.StatusCreated {
				t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
			}

			assess := doRequest(t, requestSpec{
				method: http.MethodPost,
				path:   "/triage/tickets/" + ticketID + "/assess",
				body: map[string]any{
					"priority":        tc.priority,
					"heart_rate_bpm":  tc.hr,
					"temperature_c10": tc.temp,
					"assessed_by":     "nurse-1",
					"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
				},
				role:  "Nurse",
				actor: "nurse-1",
			})
			if assess.Code != tc.want {
				t.Fatalf("assess status = %d, want %d, body = %s", assess.Code, tc.want, assess.Body.String())
			}
			wantEvents := 1
			if tc.want == http.StatusOK {
				wantEvents = 2
			}
			if got := countStreamEvents(t, "triage_ticket", ticketID); got != wantEvents {
				t.Fatalf("events = %d, want %d", got, wantEvents)
			}
		})
	}
}

func TestConcurrentOCCCheckInAndAssess(t *testing.T) {
	t.Run("concurrent check-in same payload", func(t *testing.T) {
		ticketID := newID(t, "ticket-occ-dup")
		body, err := json.Marshal(map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    newID(t, "patient-occ-dup"),
			"patient_name":  "Leslie Lamport",
			"contact_phone": "+1-555-0170",
			"complaint":     "Allergy",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		codes := runConcurrentRequests(2, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			role:   "Receptionist",
			actor:  "receptionist-1",
		}, body)
		for _, code := range codes {
			if code != http.StatusCreated {
				t.Fatalf("concurrent duplicate check-in codes = %v, want [201 201]", codes)
			}
		}
		if got := countStreamEvents(t, "triage_ticket", ticketID); got != 1 {
			t.Fatalf("events = %d, want 1", got)
		}
	})

	t.Run("concurrent check-in differing payload", func(t *testing.T) {
		ticketID := newID(t, "ticket-occ-diff")
		patientID := newID(t, "patient-occ-diff")
		first, err := json.Marshal(map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "John Backus",
			"contact_phone": "+1-555-0171",
			"complaint":     "Nausea",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatalf("marshal first body: %v", err)
		}
		second, err := json.Marshal(map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "John Backus",
			"contact_phone": "+1-555-0171",
			"complaint":     "Rash",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatalf("marshal second body: %v", err)
		}
		spec := requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			role:   "Receptionist",
			actor:  "receptionist-1",
		}
		codes := runConcurrentPayloads([]requestPayload{
			{spec: spec, body: first},
			{spec: spec, body: second},
		})
		if !hasCode(codes, http.StatusCreated) || !hasCode(codes, http.StatusConflict) {
			t.Fatalf("concurrent differing check-in codes = %v, want one 201 and one 409", codes)
		}
		if got := countStreamEvents(t, "triage_ticket", ticketID); got != 1 {
			t.Fatalf("events = %d, want 1", got)
		}
	})

	t.Run("concurrent assess", func(t *testing.T) {
		ticketID := newID(t, "ticket-occ-assess")
		checkIn := doRequest(t, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets",
			body: map[string]any{
				"ticket_id":     ticketID,
				"patient_id":    newID(t, "patient-occ-assess"),
				"patient_name":  "Frances Allen",
				"contact_phone": "+1-555-0172",
				"complaint":     "Back pain",
				"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
			},
			role:  "Receptionist",
			actor: "receptionist-1",
		})
		if checkIn.Code != http.StatusCreated {
			t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
		}
		body, err := json.Marshal(map[string]any{
			"priority":        "urgent",
			"heart_rate_bpm":  105,
			"temperature_c10": 381,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		})
		if err != nil {
			t.Fatalf("marshal assess body: %v", err)
		}
		codes := runConcurrentRequests(2, requestSpec{
			method: http.MethodPost,
			path:   "/triage/tickets/" + ticketID + "/assess",
			role:   "Nurse",
			actor:  "nurse-1",
		}, body)
		if !hasCode(codes, http.StatusOK) || !hasCode(codes, http.StatusConflict) {
			t.Fatalf("concurrent assess codes = %v, want one 200 and one 409", codes)
		}
		if got := countStreamEvents(t, "triage_ticket", ticketID); got != 2 {
			t.Fatalf("events = %d, want 2", got)
		}
	})
}

type requestPayload struct {
	spec requestSpec
	body []byte
}

func runConcurrentRequests(n int, spec requestSpec, body []byte) []int {
	payloads := make([]requestPayload, n)
	for i := range payloads {
		payloads[i] = requestPayload{spec: spec, body: body}
	}
	return runConcurrentPayloads(payloads)
}

func runConcurrentPayloads(payloads []requestPayload) []int {
	codes := make(chan int, len(payloads))
	start := make(chan struct{})
	for i := range payloads {
		payload := payloads[i]
		go func() {
			<-start
			rec := performRequest(payload.spec, payload.body)
			codes <- rec.Code
		}()
	}
	close(start)
	results := make([]int, 0, len(payloads))
	for range payloads {
		results = append(results, <-codes)
	}
	return results
}

func hasCode(codes []int, want int) bool {
	for _, code := range codes {
		if code == want {
			return true
		}
	}
	return false
}

func TestTriageQueueProjectionVersionGuard(t *testing.T) {
	ticketID := newID(t, "ticket-guard")
	patientID := newID(t, "patient-guard")
	checkIn := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets",
		body: map[string]any{
			"ticket_id":     ticketID,
			"patient_id":    patientID,
			"patient_name":  "Ken Thompson",
			"contact_phone": "+1-555-0180",
			"complaint":     "Burn",
			"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Receptionist",
		actor: "receptionist-1",
	})
	if checkIn.Code != http.StatusCreated {
		t.Fatalf("check-in status = %d, want 201, body = %s", checkIn.Code, checkIn.Body.String())
	}
	assess := doRequest(t, requestSpec{
		method: http.MethodPost,
		path:   "/triage/tickets/" + ticketID + "/assess",
		body: map[string]any{
			"priority":        "urgent",
			"heart_rate_bpm":  99,
			"temperature_c10": 379,
			"assessed_by":     "nurse-1",
			"assessed_at":     time.Now().UTC().Format(time.RFC3339Nano),
		},
		role:  "Nurse",
		actor: "nurse-1",
	})
	if assess.Code != http.StatusOK {
		t.Fatalf("assess status = %d, want 200, body = %s", assess.Code, assess.Body.String())
	}

	var beforeVersion int64
	var beforeStatus string
	if err := testApp.Pool.QueryRow(context.Background(),
		`SELECT version, status FROM triage_queue WHERE ticket_id = $1`, ticketID,
	).Scan(&beforeVersion, &beforeStatus); err != nil {
		t.Fatalf("load triage_queue before stale projection: %v", err)
	}
	if beforeVersion != 2 || beforeStatus != "triaged" {
		t.Fatalf("before stale projection version=%d status=%q, want 2 triaged", beforeVersion, beforeStatus)
	}

	oldPayload, err := json.Marshal(map[string]any{
		"ticket_id":     ticketID,
		"patient_id":    patientID,
		"patient_name":  "Ken Thompson",
		"complaint":     "Burn",
		"checked_in_at": time.Now().UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		t.Fatalf("marshal stale checked-in payload: %v", err)
	}
	projection := triageprojections.NewTriageQueueProjection(new(encpostgres.Store), triagepersistence.ContactPhoneScope)
	tx, err := testApp.Pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin projection tx: %v", err)
	}
	if err := projection.Handle(context.Background(), tx, store.PersistedEvent{
		StreamType:    "triage_ticket",
		StreamID:      ticketID,
		StreamVersion: 1,
		EventType:     "PatientCheckedIn",
		Payload:       oldPayload,
	}); err != nil {
		_ = tx.Rollback(context.Background())
		t.Fatalf("handle stale projection: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit stale projection: %v", err)
	}

	var afterVersion int64
	var afterStatus string
	if err := testApp.Pool.QueryRow(context.Background(),
		`SELECT version, status FROM triage_queue WHERE ticket_id = $1`, ticketID,
	).Scan(&afterVersion, &afterStatus); err != nil {
		t.Fatalf("load triage_queue after stale projection: %v", err)
	}
	if afterVersion != beforeVersion || afterStatus != beforeStatus {
		t.Fatalf("stale projection mutated row: version=%d status=%q, want version=%d status=%q",
			afterVersion, afterStatus, beforeVersion, beforeStatus)
	}
}
