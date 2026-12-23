package reactors

import (
	"context"
	"encoding/json"
	"errors"

	"eventsalsa.dev/consumer/failure"
	eventsalsaenc "eventsalsa.dev/encryption"
	"eventsalsa.dev/store"
)

// classifyDecodeError marks corrupt or incompatible events permanent while keeping
// transient dependency failures retryable.
func classifyDecodeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	switch {
	case errors.Is(err, store.ErrUnknownEvent),
		errors.Is(err, eventsalsaenc.ErrDecryption),
		errors.Is(err, eventsalsaenc.ErrKeyNotFound),
		errors.Is(err, eventsalsaenc.ErrKeyRevoked),
		errors.Is(err, eventsalsaenc.ErrKeyDestroyed),
		errors.Is(err, eventsalsaenc.ErrInvalidKeySize):
		return failure.Permanent(err)
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntaxErr) || errors.As(err, &typeErr) {
		return failure.Permanent(err)
	}
	return failure.Retryable(err)
}
