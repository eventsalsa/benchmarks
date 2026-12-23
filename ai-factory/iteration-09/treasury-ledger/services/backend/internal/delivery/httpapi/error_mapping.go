package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	transferspublic "example.com/treasury-ledger/internal/component/transfers/public"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// NewError implements ogen's common error mapping.
func (h *Handler) NewError(_ context.Context, err error) *ogen.ErrorResponseStatusCode {
	var securityErr *ogenerrors.SecurityError
	if errors.As(err, &securityErr) {
		if errors.Is(securityErr.Err, ErrForbidden) {
			return errorResponse(http.StatusForbidden, "forbidden", "authenticated principal lacks required role")
		}
		return errorResponse(http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
	}
	var decodeRequestErr *ogenerrors.DecodeRequestError
	if errors.As(err, &decodeRequestErr) {
		return errorResponse(http.StatusBadRequest, "invalid_request", "request body is invalid")
	}
	var decodeParamErr *ogenerrors.DecodeParamError
	if errors.As(err, &decodeParamErr) {
		return errorResponse(http.StatusBadRequest, "invalid_request", "request parameters are invalid")
	}
	return errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
}

func errorResponse(status int, code, message string) *ogen.ErrorResponseStatusCode {
	return &ogen.ErrorResponseStatusCode{
		StatusCode: status,
		Response: ogen.ErrorResponse{
			Error: ogen.ErrorDetail{Code: code, Message: message},
		},
	}
}

func mapTransfersCommandError(err error) error {
	switch {
	case errors.Is(err, transferspublic.ErrTransferNotFound):
		return errorResponse(http.StatusNotFound, "transfer_not_found", "transfer not found")
	case errors.Is(err, transferspublic.ErrTransferAlreadyExists):
		return errorResponse(http.StatusConflict, "transfer_already_exists", "transfer already exists")
	case errors.Is(err, transferspublic.ErrInvalidAmount):
		return errorResponse(http.StatusUnprocessableEntity, "invalid_amount", "amount_minor must be positive")
	case errors.Is(err, transferspublic.ErrInvalidCurrency):
		return errorResponse(http.StatusUnprocessableEntity, "invalid_currency", "currency must be three uppercase letters")
	case errors.Is(err, transferspublic.ErrInvalidAccountDetails):
		return errorResponse(http.StatusUnprocessableEntity, "invalid_account_details", "banking details are invalid")
	case errors.Is(err, transferspublic.ErrProviderReferenceMissing):
		return errorResponse(http.StatusBadRequest, "provider_reference_required", "provider_reference is required")
	case errors.Is(err, transferspublic.ErrFailureCodeMissing):
		return errorResponse(http.StatusBadRequest, "failure_code_required", "failure_code is required for failed transfers")
	case errors.Is(err, transferspublic.ErrInvalidProviderStatus):
		return errorResponse(http.StatusBadRequest, "invalid_provider_status", "provider status is unsupported")
	default:
		return errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func mapWebhookCommandError(err error) error {
	if errors.Is(err, transferspublic.ErrTransferNotFound) {
		return errorResponse(http.StatusNotFound, "transfer_not_found", "transfer not found")
	}
	return mapTransfersCommandError(err)
}

func mapTransfersQueryError(err error) error {
	if errors.Is(err, transferspublic.ErrTransferNotFound) {
		return errorResponse(http.StatusNotFound, "transfer_not_found", "transfer not found")
	}
	return errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
}
