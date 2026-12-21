package deliveryhttp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"eventsalsa.dev/cqrs/command"

	expensespublic "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public"
	payoutspublic "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public"
)

func statusForError(err error) int {
	switch {
	case errors.Is(err, expensespublic.ErrExpenseNotFound),
		errors.Is(err, payoutspublic.ErrPayoutNotFound):
		return http.StatusNotFound
	case errors.Is(err, expensespublic.ErrInvalidExpense),
		errors.Is(err, expensespublic.ErrInvalidReceipt),
		errors.Is(err, expensespublic.ErrInvalidApprover),
		errors.Is(err, expensespublic.ErrMissingRejectionReason),
		errors.Is(err, payoutspublic.ErrInvalidPayout),
		errors.Is(err, payoutspublic.ErrInvalidWebhook),
		errors.Is(err, payoutspublic.ErrInvalidFailureReason):
		return http.StatusBadRequest
	case errors.Is(err, expensespublic.ErrSelfApprovalForbidden):
		return http.StatusForbidden
	case errors.Is(err, expensespublic.ErrExpenseAlreadyExists),
		errors.Is(err, expensespublic.ErrExpenseAlreadyDecided),
		errors.Is(err, payoutspublic.ErrPayoutAlreadyTerminal),
		errors.Is(err, payoutspublic.ErrPayoutAlreadySettled),
		errors.Is(err, payoutspublic.ErrPayoutNotRetryable),
		errors.Is(err, payoutspublic.ErrMaxRetryAttemptsExceeded),
		errors.Is(err, expensespublic.ErrConflict),
		errors.Is(err, payoutspublic.ErrConflict):
		return http.StatusConflict
	case command.IsRejected(err):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func writeCommandError(w http.ResponseWriter, err error) {
	writeJSON(w, statusForError(err), map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request body is required"})
		return false
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		return true
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := decoder.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}
