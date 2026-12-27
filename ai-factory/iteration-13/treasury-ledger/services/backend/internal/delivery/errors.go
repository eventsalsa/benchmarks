package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"

	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

func clampInt32(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func errResp(msg string) gen.Error {
	return gen.Error{Error: msg}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// NewOgenErrorHandler maps ogen decode, validation, and security errors to
// uniform opaque 4xx responses while keeping 401 and 403 distinct.
func NewOgenErrorHandler() ogenerrors.ErrorHandler {
	return func(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
		switch {
		case errors.Is(err, ErrForbidden):
			writeJSONError(w, http.StatusForbidden, "forbidden")
		case errors.Is(err, ErrUnauthenticated), errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied):
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		default:
			var secErr *ogenerrors.SecurityError
			if errors.As(err, &secErr) {
				if errors.Is(secErr.Err, ErrForbidden) {
					writeJSONError(w, http.StatusForbidden, "forbidden")
					return
				}
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			var decParam *ogenerrors.DecodeParamError
			var decBody *ogenerrors.DecodeBodyError
			var decReq *ogenerrors.DecodeRequestError
			var decParams *ogenerrors.DecodeParamsError
			if errors.As(err, &decParam) || errors.As(err, &decBody) || errors.As(err, &decReq) || errors.As(err, &decParams) {
				writeJSONError(w, http.StatusBadRequest, "invalid request")
				return
			}
			writeJSONError(w, http.StatusBadRequest, "invalid request")
		}
	}
}
