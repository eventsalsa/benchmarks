// Package rest mounts authenticated REST endpoints over the wired command and query buses.
package rest

import (
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

// Server adapts command and query buses onto HTTP handlers.
type Server struct {
	commands *command.Bus
	queries  *query.Bus
}

// NewRouter builds the authenticated HTTP router for treasury-ledger.
func NewRouter(commands *command.Bus, queries *query.Bus) http.Handler {
	s := &Server{commands: commands, queries: queries}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /expenses", s.handleSubmitExpense)
	mux.HandleFunc("POST /expenses/{expense_id}/receipts", s.handleAttachReceipt)
	mux.HandleFunc("POST /expenses/{expense_id}/approve", s.handleApproveExpense)
	mux.HandleFunc("POST /expenses/{expense_id}/reject", s.handleRejectExpense)
	mux.HandleFunc("GET /expenses/{expense_id}", s.handleGetExpense)
	mux.HandleFunc("POST /payouts/{payout_id}/retry", s.handleRetryPayout)
	mux.HandleFunc("GET /payouts/{payout_id}", s.handleGetPayout)
	return authMiddleware(mux)
}
