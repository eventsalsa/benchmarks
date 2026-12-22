package http

import (
	"context"
	"errors"
	stdhttp "net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	"eventsalsa.dev/cqrs/command"

	"example.com/library-loans/services/backend/internal/component/lending/public"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// NewError maps handler, security, and decode failures to OpenAPI Problem responses.
func (h *httpHandler) NewError(_ context.Context, err error) *api.ProblemResponseStatusCode {
	status, code, message := mapError(err)
	return &api.ProblemResponseStatusCode{
		StatusCode: status,
		Response: api.Problem{
			Code:    code,
			Message: message,
		},
	}
}

func mapError(err error) (int, string, string) {
	if err == nil {
		return stdhttp.StatusInternalServerError, "internal", "internal server error"
	}
	switch {
	case errors.Is(err, ErrForbidden):
		return stdhttp.StatusForbidden, "forbidden", "caller role is not allowed for this operation"
	case errors.Is(err, ErrUnauthorized):
		return stdhttp.StatusUnauthorized, "unauthorized", "missing or invalid bearer token"
	case errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
		return stdhttp.StatusUnauthorized, "unauthorized", "missing or invalid bearer token"
	}
	var securityErr *ogenerrors.SecurityError
	if errors.As(err, &securityErr) {
		if errors.Is(securityErr.Err, ErrForbidden) {
			return stdhttp.StatusForbidden, "forbidden", "caller role is not allowed for this operation"
		}
		return stdhttp.StatusUnauthorized, "unauthorized", "missing or invalid bearer token"
	}
	switch {
	case errors.Is(err, public.ErrCopyNotFound):
		return stdhttp.StatusNotFound, "copy_not_found", public.ErrCopyNotFound.Error()
	case errors.Is(err, public.ErrLateFeeNotFound):
		return stdhttp.StatusNotFound, "late_fee_not_found", public.ErrLateFeeNotFound.Error()
	case errors.Is(err, public.ErrCopyAlreadyExists):
		return stdhttp.StatusConflict, "copy_already_exists", public.ErrCopyAlreadyExists.Error()
	case errors.Is(err, public.ErrCopyUnavailable):
		return stdhttp.StatusConflict, "copy_unavailable", public.ErrCopyUnavailable.Error()
	case errors.Is(err, public.ErrCopyNotCheckedOut):
		return stdhttp.StatusConflict, "copy_not_checked_out", public.ErrCopyNotCheckedOut.Error()
	case errors.Is(err, public.ErrNotBorrower):
		return stdhttp.StatusConflict, "not_borrower", public.ErrNotBorrower.Error()
	case errors.Is(err, public.ErrReservationNotFound):
		return stdhttp.StatusNotFound, "reservation_not_found", public.ErrReservationNotFound.Error()
	case errors.Is(err, public.ErrNotReservationOwner):
		return stdhttp.StatusForbidden, "not_reservation_owner", public.ErrNotReservationOwner.Error()
	case errors.Is(err, public.ErrReservationAlreadyActive):
		return stdhttp.StatusConflict, "reservation_already_active", public.ErrReservationAlreadyActive.Error()
	case errors.Is(err, public.ErrCopyAvailableForCheckout):
		return stdhttp.StatusConflict, "copy_available_for_checkout", public.ErrCopyAvailableForCheckout.Error()
	case errors.Is(err, public.ErrCopyReservedForAnotherPatron):
		return stdhttp.StatusConflict, "copy_reserved_for_another_patron", public.ErrCopyReservedForAnotherPatron.Error()
	case errors.Is(err, public.ErrInvalidArgument):
		return stdhttp.StatusBadRequest, "invalid_argument", err.Error()
	case errors.Is(err, public.ErrPatronErased):
		return stdhttp.StatusConflict, "patron_erased", public.ErrPatronErased.Error()
	}
	if isDecodeError(err) {
		return stdhttp.StatusBadRequest, "invalid_request", err.Error()
	}
	if command.IsRejected(err) {
		return stdhttp.StatusConflict, "rejected", err.Error()
	}
	if code := ogenerrors.ErrorCode(err); code >= stdhttp.StatusBadRequest && code < stdhttp.StatusInternalServerError {
		return code, "invalid_request", err.Error()
	}
	return stdhttp.StatusInternalServerError, "internal", "internal server error"
}

func isDecodeError(err error) bool {
	var reqErr *ogenerrors.DecodeRequestError
	var paramsErr *ogenerrors.DecodeParamsError
	return errors.As(err, &reqErr) || errors.As(err, &paramsErr)
}
