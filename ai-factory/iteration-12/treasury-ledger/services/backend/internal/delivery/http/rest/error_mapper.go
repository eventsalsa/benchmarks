package rest

import (
	"context"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"github.com/ogen-go/ogen/ogenerrors"

	ledgerpub "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

func mapError(err error) *oapi.ErrorResponseStatusCode {
	switch {
	case errors.Is(err, errUnauthorized):
		return &oapi.ErrorResponseStatusCode{
			StatusCode: http.StatusUnauthorized,
			Response:   oapi.ErrorResponse{Error: "unauthorized"},
		}
	case errors.Is(err, transferspub.ErrNotFound), errors.Is(err, ledgerpub.ErrNotFound):
		return &oapi.ErrorResponseStatusCode{
			StatusCode: http.StatusNotFound,
			Response:   oapi.ErrorResponse{Error: "not found"},
		}
	case errors.Is(err, transferspub.ErrConflict), errors.Is(err, ledgerpub.ErrConflict):
		return &oapi.ErrorResponseStatusCode{
			StatusCode: http.StatusConflict,
			Response:   oapi.ErrorResponse{Error: "conflict"},
		}
	case errors.Is(err, transferspub.ErrInvalidTransfer),
		errors.Is(err, ledgerpub.ErrInvalidAccount),
		errors.Is(err, ledgerpub.ErrInvalidEntry),
		command.IsRejected(err):
		return &oapi.ErrorResponseStatusCode{
			StatusCode: http.StatusBadRequest,
			Response:   oapi.ErrorResponse{Error: "invalid request"},
		}
	default:
		return &oapi.ErrorResponseStatusCode{
			StatusCode: http.StatusInternalServerError,
			Response:   oapi.ErrorResponse{Error: "internal error"},
		}
	}
}

// ErrorHandler renders uniform, non-disclosing JSON errors for ogen security,
// validation, and decode failures.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")
	var secErr *ogenerrors.SecurityError
	switch {
	case errors.As(err, &secErr), errors.Is(err, errUnauthorized):
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	case errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid request"}`))
	}
}
