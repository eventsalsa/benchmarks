package subscribers

import (
	"errors"
	"fmt"
	"testing"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/encryption"

	"clinic-queue/backend/internal/component/consultation/infra/messaging"
)

func TestClassifySealedPayloadErrorPermanentAndTransient(t *testing.T) {
	permanent := []error{
		fmt.Errorf("%w: missing fields", messaging.ErrMalformedSealedPayload),
		fmt.Errorf("%w: algorithm", messaging.ErrUnsupportedAlgorithm),
		fmt.Errorf("envelope open: %w", encryption.ErrDecryption),
		fmt.Errorf("envelope open: %w", encryption.ErrInvalidConfig),
	}
	for _, err := range permanent {
		classified := classifySealedPayloadError(err)
		if !failure.IsPermanent(classified) {
			t.Fatalf("error %v must be classified permanent", err)
		}
		if !errors.Is(classified, err) {
			t.Fatalf("classified error lost original error chain for %v", err)
		}
	}

	transient := []error{
		errors.New("kms unavailable"),
		fmt.Errorf("envelope open: %w", encryption.ErrKeyNotFound),
		fmt.Errorf("unwrap: %w", encryption.ErrKeyRevoked),
	}
	for _, err := range transient {
		classified := classifySealedPayloadError(err)
		if failure.IsPermanent(classified) {
			t.Fatalf("error %v must stay retryable", err)
		}
		if !errors.Is(classified, err) {
			t.Fatalf("classified error lost original error chain for %v", err)
		}
	}
}
