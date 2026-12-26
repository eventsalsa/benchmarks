package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	auditpub "github.com/example/library-loans/services/backend/internal/component/audit/public"
	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func mapError(err error) (int, string) {
	switch {
	case errors.Is(err, errUnauthorized):
		return http.StatusUnauthorized, "unauthorized"
	case errors.Is(err, errForbidden):
		return http.StatusForbidden, "forbidden"
	case errors.Is(err, patronspub.ErrInvalidInput),
		errors.Is(err, catalogpub.ErrInvalidInput),
		errors.Is(err, lendingpub.ErrInvalidInput),
		errors.Is(err, finespub.ErrInvalidInput),
		errors.Is(err, auditpub.ErrInvalidInput):
		return http.StatusBadRequest, "invalid request"
	case errors.Is(err, patronspub.ErrNotFound),
		errors.Is(err, catalogpub.ErrNotFound),
		errors.Is(err, lendingpub.ErrNotFound),
		errors.Is(err, finespub.ErrNotFound):
		return http.StatusNotFound, "resource not found"
	case errors.Is(err, patronspub.ErrErased):
		return http.StatusGone, "resource unavailable"
	case errors.Is(err, patronspub.ErrConflict),
		errors.Is(err, catalogpub.ErrConflict),
		errors.Is(err, lendingpub.ErrConflict),
		errors.Is(err, finespub.ErrConflict):
		return http.StatusConflict, "conflict"
	default:
		return http.StatusInternalServerError, "internal error"
	}
}

func (h *Handler) NewError(_ context.Context, err error) *oas.ErrorResponseStatusCode {
	code, msg := mapError(err)
	return &oas.ErrorResponseStatusCode{
		StatusCode: code,
		Response:   oas.ErrorResponse{Error: msg},
	}
}

// ErrorHandler ensures ogen security/decode errors return uniform, non-disclosing JSON responses.
func ErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusBadRequest
	msg := "invalid request"

	var secErr *ogenerrors.SecurityError
	if errors.Is(err, errForbidden) {
		status = http.StatusForbidden
		msg = "forbidden"
	} else if errors.As(err, &secErr) || errors.Is(err, errUnauthorized) || errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
		status = http.StatusUnauthorized
		msg = "unauthorized"
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
