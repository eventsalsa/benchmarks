package deliveryhttp

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/commands"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/queries"
)

// PayoutsHandlers serves the payouts REST endpoints.
type PayoutsHandlers struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewPayoutsHandlers constructs Payout HTTP handlers.
func NewPayoutsHandlers(commands *command.Bus, queries *query.Bus) *PayoutsHandlers {
	return &PayoutsHandlers{commands: commands, queries: queries}
}

// Retry handles POST /payouts/{id}/retry using the FinanceOps actor path.
func (h *PayoutsHandlers) Retry(w http.ResponseWriter, r *http.Request) {
	actor, ctx, ok := authenticate(w, r)
	if !ok {
		return
	}
	if !requireRole(w, actor, RoleFinanceOps) {
		return
	}

	var body struct{}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	cmd := commands.RetryPayout{
		PayoutID:    r.PathValue("id"),
		RequestedBy: "finance-ops:" + actor.ID,
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"payout_id": cmd.PayoutID, "status": "retried"})
}

// List handles GET /payouts.
func (h *PayoutsHandlers) List(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := authenticate(w, r); !ok {
		return
	}
	entries, err := query.Execute[[]queries.PayoutLedgerEntry](r.Context(), h.queries, queries.ListPayoutLedger{})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

// Get handles GET /payouts/{id}.
func (h *PayoutsHandlers) Get(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := authenticate(w, r); !ok {
		return
	}
	entry, err := query.Execute[queries.PayoutLedgerEntry](r.Context(), h.queries, queries.GetPayoutLedger{
		PayoutID: r.PathValue("id"),
	})
	if err != nil {
		writeCommandError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}
