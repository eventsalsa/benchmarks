package lendinghttp

import (
	"context"
	"errors"
	"net/http"

	"eventsalsa.dev/cqrs/command"
	"example.com/library-lending/backend/internal/component/lending/public"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
	"github.com/ogen-go/ogen/ogenerrors"
)

func (h *Handler) NewError(_ context.Context, err error) *ogen.ErrorStatusCode {
	var securityErr *ogenerrors.SecurityError
	if errors.As(err, &securityErr) {
		if errors.Is(securityErr.Err, ErrForbidden) {
			return errorStatus(http.StatusForbidden, "forbidden", "insufficient scope")
		}
		return errorStatus(http.StatusUnauthorized, "unauthorized", "invalid or missing bearer token")
	}

	if errors.Is(err, ErrForbidden) {
		return errorStatus(http.StatusForbidden, "forbidden", "insufficient scope")
	}
	if errors.Is(err, ErrUnauthorized) {
		return errorStatus(http.StatusUnauthorized, "unauthorized", "invalid or missing bearer token")
	}
	if code := ogenerrors.ErrorCode(err); code >= 400 && code < 500 {
		return errorStatus(http.StatusBadRequest, "invalid_input", "invalid request")
	}
	if errors.Is(err, public.ErrNotFound) || isNotFound(err) {
		return errorStatus(http.StatusNotFound, "not_found", publicError(err).Error())
	}
	if isConflict(err) {
		return errorStatus(http.StatusConflict, "conflict", publicError(err).Error())
	}
	if isInvalidInput(err) || command.IsRejected(err) {
		return errorStatus(http.StatusBadRequest, "invalid_input", publicError(err).Error())
	}
	return errorStatus(http.StatusInternalServerError, "internal_error", "internal server error")
}

func errorStatus(status int, code, message string) *ogen.ErrorStatusCode {
	return &ogen.ErrorStatusCode{
		StatusCode: status,
		Response: ogen.Error{
			Code:    code,
			Message: message,
		},
	}
}

func publicError(err error) error {
	for _, sentinel := range allPublicSentinels() {
		if errors.Is(err, sentinel) {
			return sentinel
		}
	}
	return err
}

func allPublicSentinels() []error {
	return []error{
		public.ErrPatronNotFound,
		public.ErrPatronAlreadyRegistered,
		public.ErrInvalidFullName,
		public.ErrInvalidEmail,
		public.ErrInvalidPhone,
		public.ErrPatronContactErased,
		public.ErrPatronSuspended,
		public.ErrCopyNotFound,
		public.ErrCopyAlreadyExists,
		public.ErrInvalidCopyTitle,
		public.ErrCopyQuarantined,
		public.ErrCopyNotOnLoan,
		public.ErrCopyNotAvailable,
		public.ErrLoanNotFound,
		public.ErrLoanAlreadyExists,
		public.ErrLoanAlreadyReturned,
		public.ErrInvalidDueDate,
		public.ErrInvalidReturnCondition,
		public.ErrInvalidReturnTime,
		public.ErrInvalidLateFee,
		public.ErrLateFeeConflict,
		public.ErrLateFeeNotFound,
		public.ErrReturnAuditConflict,
		public.ErrNotFound,
		public.ErrConflict,
		public.ErrInvalidInput,
		public.ErrConcurrencyConflict,
	}
}

func isNotFound(err error) bool {
	return errors.Is(err, public.ErrPatronNotFound) ||
		errors.Is(err, public.ErrCopyNotFound) ||
		errors.Is(err, public.ErrLoanNotFound) ||
		errors.Is(err, public.ErrLateFeeNotFound)
}

func isConflict(err error) bool {
	return errors.Is(err, public.ErrPatronAlreadyRegistered) ||
		errors.Is(err, public.ErrPatronContactErased) ||
		errors.Is(err, public.ErrPatronSuspended) ||
		errors.Is(err, public.ErrCopyAlreadyExists) ||
		errors.Is(err, public.ErrCopyQuarantined) ||
		errors.Is(err, public.ErrCopyNotOnLoan) ||
		errors.Is(err, public.ErrCopyNotAvailable) ||
		errors.Is(err, public.ErrLoanAlreadyExists) ||
		errors.Is(err, public.ErrLoanAlreadyReturned) ||
		errors.Is(err, public.ErrLateFeeConflict) ||
		errors.Is(err, public.ErrReturnAuditConflict) ||
		errors.Is(err, public.ErrConflict) ||
		errors.Is(err, public.ErrConcurrencyConflict)
}

func isInvalidInput(err error) bool {
	return errors.Is(err, public.ErrInvalidFullName) ||
		errors.Is(err, public.ErrInvalidEmail) ||
		errors.Is(err, public.ErrInvalidPhone) ||
		errors.Is(err, public.ErrInvalidCopyTitle) ||
		errors.Is(err, public.ErrInvalidDueDate) ||
		errors.Is(err, public.ErrInvalidReturnCondition) ||
		errors.Is(err, public.ErrInvalidReturnTime) ||
		errors.Is(err, public.ErrInvalidLateFee) ||
		errors.Is(err, public.ErrInvalidInput)
}
