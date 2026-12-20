package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"

	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
)

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, err error) {
	status := statusForError(err)
	message := err.Error()
	if status == http.StatusInternalServerError {
		message = "internal server error"
	}
	writeJSON(w, status, errorResponse{Error: message})
}

func writeAuthError(w http.ResponseWriter, err error) {
	var authErr *authError
	if errors.As(err, &authErr) {
		writeJSON(w, authErr.status, errorResponse{Error: authErr.message})
		return
	}
	writeError(w, err)
}

func writeBadRequest(w http.ResponseWriter, message string) {
	writeJSON(w, http.StatusBadRequest, errorResponse{Error: message})
}

func statusForError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if errors.Is(err, expensequeries.ErrExpenseNotFound) || errors.Is(err, reimbursementqueries.ErrReimbursementNotFound) {
		return http.StatusNotFound
	}
	if !command.IsRejected(err) {
		return http.StatusInternalServerError
	}
	switch err.Error() {
	case "expense not found", "payout not found":
		return http.StatusNotFound
	case "wrong employee", "self approval forbidden", "self rejection forbidden":
		return http.StatusForbidden
	case "expense already exists", "duplicate line conflict", "expense not pending",
		"expense already rejected", "expense already approved",
		"payout already failed", "payout already succeeded":
		return http.StatusConflict
	default:
		return http.StatusUnprocessableEntity
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
