package http

import (
	"bytes"
	"io"
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

var protoJSONMarshal = protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}

// ReceptionHandler exposes reception command and query HTTP endpoints.
type ReceptionHandler struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewReceptionHandler constructs the reception HTTP resource handler.
func NewReceptionHandler(
	commands *command.Bus,
	queries *query.Bus,
) *ReceptionHandler {
	if commands == nil || queries == nil {
		panic("delivery http: command and query buses are required")
	}
	return &ReceptionHandler{commands: commands, queries: queries}
}

// RegisterPatient handles POST /v1/reception/patients.
func (h *ReceptionHandler) RegisterPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.RegisterPatient{}
	if !decodeProtoBody(w, r, cmd) {
		return
	}
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// CheckInPatient handles POST /v1/reception/check-ins.
func (h *ReceptionHandler) CheckInPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.CheckInPatient{}
	if !decodeProtoBody(w, r, cmd) {
		return
	}
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CallNextPatient handles POST /v1/reception/queue/next.
func (h *ReceptionHandler) CallNextPatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.CallNextPatient{}
	if !decodeProtoBody(w, r, cmd) {
		return
	}
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ErasePatient handles POST /v1/reception/patients/{patient_id}/erase.
func (h *ReceptionHandler) ErasePatient(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.ErasePatient{}
	if !decodeOptionalProtoBody(w, r, cmd) {
		return
	}
	cmd.PatientId = r.PathValue("patient_id")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetPatientByID handles GET /v1/reception/patients/{patient_id}.
func (h *ReceptionHandler) GetPatientByID(w http.ResponseWriter, r *http.Request) {
	q := &receptionqueries.GetPatientByID{PatientId: r.PathValue("patient_id")}
	resp, err := query.Execute[*receptionqueries.GetPatientByIDResponse](r.Context(), h.queries, q)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

// FindPatient handles GET /v1/reception/patients?email=... or ?phone=...
func (h *ReceptionHandler) FindPatient(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	phone := r.URL.Query().Get("phone")
	switch {
	case email != "":
		resp, err := query.Execute[*receptionqueries.FindPatientByEmailResponse](
			r.Context(), h.queries, &receptionqueries.FindPatientByEmail{Email: email},
		)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeProtoJSON(w, http.StatusOK, resp)
	case phone != "":
		resp, err := query.Execute[*receptionqueries.FindPatientByPhoneResponse](
			r.Context(), h.queries, &receptionqueries.FindPatientByPhone{Phone: phone},
		)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		writeProtoJSON(w, http.StatusOK, resp)
	default:
		writeJSONError(w, http.StatusBadRequest, "email or phone query parameter is required")
	}
}

// GetClinicQueue handles GET /v1/reception/clinics/{clinic_id}/queue.
func (h *ReceptionHandler) GetClinicQueue(w http.ResponseWriter, r *http.Request) {
	q := &receptionqueries.GetClinicQueue{ClinicId: r.PathValue("clinic_id")}
	resp, err := query.Execute[*receptionqueries.GetClinicQueueResponse](r.Context(), h.queries, q)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}

func decodeProtoBody(w http.ResponseWriter, r *http.Request, msg proto.Message) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	if len(body) == 0 {
		writeJSONError(w, http.StatusBadRequest, "request body is required")
		return false
	}
	if err := protojson.Unmarshal(body, msg); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func decodeOptionalProtoBody(w http.ResponseWriter, r *http.Request, msg proto.Message) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return true
	}
	if err := protojson.Unmarshal(body, msg); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeProtoJSON(w http.ResponseWriter, status int, msg proto.Message) {
	payload, err := protoJSONMarshal.Marshal(msg)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}
