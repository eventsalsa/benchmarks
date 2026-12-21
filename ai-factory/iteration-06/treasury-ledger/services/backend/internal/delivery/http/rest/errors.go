package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: message})
}

func writeMappedError(w http.ResponseWriter, err error) {
	writeError(w, mapError(err), err.Error())
}

// mapError maps public context sentinels to HTTP status codes.
func mapError(err error) int {
	switch {
	case errors.Is(err, expensespublic.ErrExpenseNotFound),
		errors.Is(err, payoutspublic.ErrPayoutNotFound):
		return http.StatusNotFound
	case errors.Is(err, expensespublic.ErrSelfApprovalForbidden):
		return http.StatusForbidden
	case errors.Is(err, expensespublic.ErrInvalidExpenseID),
		errors.Is(err, expensespublic.ErrInvalidEmployeeID),
		errors.Is(err, expensespublic.ErrAmountMustBePositive),
		errors.Is(err, expensespublic.ErrUnsupportedCurrency),
		errors.Is(err, expensespublic.ErrDescriptionRequired),
		errors.Is(err, expensespublic.ErrInvalidReceiptID),
		errors.Is(err, expensespublic.ErrFilenameRequired),
		errors.Is(err, expensespublic.ErrInvalidApproverID),
		errors.Is(err, expensespublic.ErrRejectionReasonRequired),
		errors.Is(err, payoutspublic.ErrInvalidPayoutID),
		errors.Is(err, payoutspublic.ErrInvalidExpenseID),
		errors.Is(err, payoutspublic.ErrInvalidEmployeeID),
		errors.Is(err, payoutspublic.ErrAmountMustBePositive),
		errors.Is(err, payoutspublic.ErrUnsupportedCurrency),
		errors.Is(err, payoutspublic.ErrGatewayRefRequired),
		errors.Is(err, payoutspublic.ErrFailureReasonRequired):
		return http.StatusBadRequest
	case errors.Is(err, expensespublic.ErrExpenseAlreadySubmitted),
		errors.Is(err, expensespublic.ErrExpenseNotPending),
		errors.Is(err, expensespublic.ErrWrongEmployee),
		errors.Is(err, expensespublic.ErrExpenseAlreadyApproved),
		errors.Is(err, expensespublic.ErrExpenseAlreadyRejected),
		errors.Is(err, expensespublic.ErrConcurrencyConflict),
		errors.Is(err, payoutspublic.ErrPayoutAlreadyFailed),
		errors.Is(err, payoutspublic.ErrPayoutAlreadyExecuted),
		errors.Is(err, payoutspublic.ErrConcurrencyConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
