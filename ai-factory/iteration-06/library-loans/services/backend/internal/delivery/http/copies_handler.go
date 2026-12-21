package httpdelivery

import (
	"encoding/json"
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

var protoJSONMarshaler = protojson.MarshalOptions{
	UseProtoNames:   true,
	EmitUnpopulated: true,
}

type CopiesHandler struct {
	commands *command.Bus
	queries  *query.Bus
}

func NewCopiesHandler(commandsBus *command.Bus, queryBus *query.Bus) *CopiesHandler {
	return &CopiesHandler{commands: commandsBus, queries: queryBus}
}

func (h *CopiesHandler) RegisterCopy(w http.ResponseWriter, r *http.Request) {
	var cmd commands.RegisterCopy
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"status":  "registered",
		"copy_id": cmd.CopyID,
	})
}

func (h *CopiesHandler) CheckoutCopy(w http.ResponseWriter, r *http.Request) {
	var cmd commands.CheckoutCopy
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd.CopyID = r.PathValue("copyID")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "checked_out",
		"copy_id": cmd.CopyID,
		"loan_id": cmd.LoanID,
	})
}

func (h *CopiesHandler) ReturnCopy(w http.ResponseWriter, r *http.Request) {
	var cmd commands.ReturnCopy
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cmd.CopyID = r.PathValue("copyID")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "returned",
		"copy_id": cmd.CopyID,
		"loan_id": cmd.LoanID,
	})
}

func (h *CopiesHandler) ListCopies(w http.ResponseWriter, r *http.Request) {
	list, err := query.Execute[*queries.CatalogCopyList](
		r.Context(),
		h.queries,
		queries.ListCatalogCopies{},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, list)
}

func (h *CopiesHandler) GetCopy(w http.ResponseWriter, r *http.Request) {
	view, err := query.Execute[*queries.CatalogCopyView](
		r.Context(),
		h.queries,
		queries.GetCatalogCopy{CopyID: r.PathValue("copyID")},
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, view)
}

func writeProtoJSON(w http.ResponseWriter, message proto.Message) {
	payload, err := protoJSONMarshaler.Marshal(message)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
