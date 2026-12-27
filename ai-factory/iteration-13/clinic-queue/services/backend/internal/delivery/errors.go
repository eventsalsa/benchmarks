package delivery

import (
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
)

func errResp(code, message string) openapi.ErrorResponse {
	return openapi.ErrorResponse{Error: code, Message: message}
}

func optNilString(s *string) openapi.OptNilString {
	if s == nil {
		return openapi.OptNilString{Set: true, Null: true}
	}
	return openapi.NewOptNilString(*s)
}

func optNilDateTimeNull() openapi.OptNilDateTime {
	return openapi.OptNilDateTime{Set: true, Null: true}
}
