package messaging

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/encryption/envelope"

	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

// Sealed payload validation refusals.
var (
	ErrMalformedSealedPayload = errors.New("consultation: malformed sealed payload")
	ErrUnsupportedAlgorithm   = errors.New("consultation: unsupported sealed payload algorithm")
)

var allowedSealedAlgorithms = map[string]struct{}{
	publicevents.SealedPayloadAlgorithmAES256GCM: {},
}

// OpenSealedPayload validates the algorithm allowlist before opening the stateless blob.
func OpenSealedPayload(
	ctx context.Context,
	env *envelope.Envelope,
	sealed *publicevents.SealedPayload,
	aad []byte,
) ([]byte, error) {
	if sealed == nil || sealed.KekId == "" || len(sealed.WrappedDek) == 0 || len(sealed.Ciphertext) == 0 {
		return nil, fmt.Errorf("%w: missing required fields", ErrMalformedSealedPayload)
	}
	if _, ok := allowedSealedAlgorithms[sealed.Algorithm]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedAlgorithm, sealed.Algorithm)
	}
	blob := envelope.SealedBlob{
		KEKID:      sealed.KekId,
		WrappedDEK: sealed.WrappedDek,
		Ciphertext: sealed.Ciphertext,
	}
	return env.Open(ctx, blob, aad)
}

// AllowedSealedAlgorithms returns a copy of the receiver algorithm allowlist for tests and diagnostics.
func AllowedSealedAlgorithms() []string {
	algorithms := make([]string, 0, len(allowedSealedAlgorithms))
	for algorithm := range allowedSealedAlgorithms {
		algorithms = append(algorithms, algorithm)
	}
	return algorithms
}
