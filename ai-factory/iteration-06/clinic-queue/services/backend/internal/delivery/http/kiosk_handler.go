package http

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	receptioncommands "clinicqueue/internal/component/reception/public/commands"
	receptionqueries "clinicqueue/internal/component/reception/public/queries"
)

// KioskHandler exposes reception kiosk token command and query HTTP endpoints.
type KioskHandler struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewKioskHandler constructs the kiosk token HTTP resource handler.
func NewKioskHandler(
	commands *command.Bus,
	queries *query.Bus,
) *KioskHandler {
	if commands == nil || queries == nil {
		panic("delivery http: command and query buses are required")
	}
	return &KioskHandler{commands: commands, queries: queries}
}

// IssueKioskToken handles POST /v1/reception/kiosks/{kiosk_id}/token.
func (h *KioskHandler) IssueKioskToken(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.IssueKioskToken{}
	if !decodeProtoBody(w, r, cmd) {
		return
	}
	cmd.KioskId = r.PathValue("kiosk_id")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RevokeKioskToken handles POST /v1/reception/kiosks/{kiosk_id}/revoke.
func (h *KioskHandler) RevokeKioskToken(w http.ResponseWriter, r *http.Request) {
	cmd := &receptioncommands.RevokeKioskToken{}
	if !decodeOptionalProtoBody(w, r, cmd) {
		return
	}
	cmd.KioskId = r.PathValue("kiosk_id")
	if err := h.commands.Dispatch(r.Context(), cmd); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetKioskSession handles GET /v1/reception/kiosks/{kiosk_id}.
func (h *KioskHandler) GetKioskSession(w http.ResponseWriter, r *http.Request) {
	q := &receptionqueries.GetKioskSession{KioskId: r.PathValue("kiosk_id")}
	resp, err := query.Execute[*receptionqueries.GetKioskSessionResponse](r.Context(), h.queries, q)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeProtoJSON(w, http.StatusOK, resp)
}
