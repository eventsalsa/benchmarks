package reactors

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"eventsalsa.dev/consumer/failure"
	eventsalsaenc "eventsalsa.dev/encryption"
	"eventsalsa.dev/store"
)

func TestClassifyDecodeError(t *testing.T) {
	permanentCases := []error{
		store.ErrUnknownEvent,
		&json.SyntaxError{},
		&json.UnmarshalTypeError{},
		fmt.Errorf("decrypt: %w", eventsalsaenc.ErrDecryption),
		fmt.Errorf("key: %w", eventsalsaenc.ErrKeyNotFound),
	}
	for _, err := range permanentCases {
		classified := classifyDecodeError(err)
		if !failure.IsPermanent(classified) {
			t.Fatalf("classifyDecodeError(%v) = %v, want permanent", err, classified)
		}
		if !errors.Is(classified, err) {
			t.Fatalf("classifyDecodeError(%v) lost cause", err)
		}
	}

	transient := errors.New("connection reset by peer")
	classified := classifyDecodeError(transient)
	if !failure.IsRetryable(classified) {
		t.Fatalf("classifyDecodeError(transient) = %v, want retryable", classified)
	}
}
