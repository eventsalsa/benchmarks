package httpdelivery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ogen-go/ogen/ogenerrors"

	ogenapi "library-loans/internal/delivery/http/ogen"
	"library-loans/internal/lending/public"
)

func hasNul(values ...string) bool {
	for _, v := range values {
		if strings.ContainsRune(v, 0) {
			return true
		}
	}
	return false
}

func (h *Handler) NewError(_ context.Context, err error) *ogenapi.ErrorResponseStatusCode {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return errResp(http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, ErrForbidden):
		return errResp(http.StatusForbidden, "forbidden")
	case errors.Is(err, public.ErrInvalidInput),
		errors.Is(err, public.ErrInvalidReturnCondition):
		return errResp(http.StatusBadRequest, err.Error())
	case errors.Is(err, public.ErrPatronNotFound),
		errors.Is(err, public.ErrCopyNotFound),
		errors.Is(err, public.ErrLoanNotFound),
		errors.Is(err, public.ErrLateFeeNotFound):
		return errResp(http.StatusNotFound, err.Error())
	case errors.Is(err, public.ErrEmailAlreadyRegistered),
		errors.Is(err, public.ErrPatronSuspended),
		errors.Is(err, public.ErrPatronNotSuspended),
		errors.Is(err, public.ErrCopyAlreadyExists),
		errors.Is(err, public.ErrCopyNotAvailable),
		errors.Is(err, public.ErrCopyNotBorrowed),
		errors.Is(err, public.ErrLoanAlreadyReturned):
		return errResp(http.StatusConflict, err.Error())
	case errors.Is(err, public.ErrPatronErased),
		errors.Is(err, public.ErrPatronKeyDestroyed):
		return errResp(http.StatusGone, err.Error())
	default:
		return errResp(http.StatusInternalServerError, "internal error")
	}
}

func errResp(code int, msg string) *ogenapi.ErrorResponseStatusCode {
	return &ogenapi.ErrorResponseStatusCode{
		StatusCode: code,
		Response:   ogenapi.ErrorResponse{Error: msg},
	}
}

// HTTPErrorHandler maps ogen security/decode errors to uniform JSON responses
// keeping 401 and 403 distinct.
func HTTPErrorHandler(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
	status := http.StatusBadRequest
	msg := "bad request"

	var secErr *ogenerrors.SecurityError
	if errors.As(err, &secErr) {
		switch {
		case errors.Is(secErr.Err, ErrForbidden):
			status = http.StatusForbidden
			msg = "forbidden"
		default:
			status = http.StatusUnauthorized
			msg = "unauthorized"
		}
	} else if errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
		status = http.StatusUnauthorized
		msg = "unauthorized"
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ogenapi.ErrorResponse{Error: msg})
}
