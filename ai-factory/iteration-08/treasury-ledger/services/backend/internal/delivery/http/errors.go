package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"github.com/ogen-go/ogen/ogenerrors"

	expensespublic "treasury-ledger/backend/internal/component/expenses/public"
	payoutspublic "treasury-ledger/backend/internal/component/payouts/public"
)

// HandleError writes JSON errors with HTTP statuses mapped from public sentinels and rejections.
func HandleError(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := statusForError(err)
	message := err.Error()
	if status == http.StatusInternalServerError {
		message = "internal server error"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func statusForError(err error) int {
	var ogenErr ogenerrors.Error
	if errors.As(err, &ogenErr) {
		return ogenErr.Code()
	}
	status, matched := publicStatusForError(err)
	if matched {
		return status
	}
	if command.IsRejected(err) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func publicStatusForError(err error) (int, bool) {
	switch {
	case errors.Is(err, errForbidden),
		errors.Is(err, expensespublic.ErrSelfApprovalForbidden):
		return http.StatusForbidden, true
	case errors.Is(err, expensespublic.ErrInvalidExpense),
		errors.Is(err, expensespublic.ErrInvalidReceipt),
		errors.Is(err, expensespublic.ErrInvalidApprover),
		errors.Is(err, expensespublic.ErrInvalidReason),
		errors.Is(err, payoutspublic.ErrInvalidPayout),
		errors.Is(err, payoutspublic.ErrInvalidOutcome),
		errors.Is(err, payoutspublic.ErrInvalidAudit):
		return http.StatusBadRequest, true
	case errors.Is(err, expensespublic.ErrExpenseNotFound),
		errors.Is(err, payoutspublic.ErrPayoutNotFound):
		return http.StatusNotFound, true
	case errors.Is(err, expensespublic.ErrExpenseAlreadyExists),
		errors.Is(err, expensespublic.ErrExpenseFinalized),
		errors.Is(err, payoutspublic.ErrPayoutConflict),
		errors.Is(err, payoutspublic.ErrInvalidState),
		errors.Is(err, payoutspublic.ErrPayoutNotRetryable),
		errors.Is(err, payoutspublic.ErrRetryLimitExceeded):
		return http.StatusConflict, true
	case errors.Is(err, expensespublic.ErrReceiptRequired),
		errors.Is(err, payoutspublic.ErrInvalidWebhook):
		return http.StatusUnprocessableEntity, true
	default:
		return 0, false
	}
}
