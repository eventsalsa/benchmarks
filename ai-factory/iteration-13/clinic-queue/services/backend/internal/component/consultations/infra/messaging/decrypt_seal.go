package messaging

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/envelope"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/events/v1"
)

const allowedAlgorithmAES256GCM = "aes-256-gcm"

// OpenPatientRegisteredSeal validates the SealedPayload allowlist, recomputes AAD from logical identity,
// and opens the stateless envelope-encrypted personal data fail-closed.
func OpenPatientRegisteredSeal(
	ctx context.Context,
	envEngine *envelope.Envelope,
	contract *receventsv1.PatientRegistered,
) (*receventsv1.PatientPersonalData, error) {
	sealed := contract.GetSealedPii()
	if sealed == nil {
		return nil, failure.Permanent(fmt.Errorf("missing sealed_pii payload"))
	}
	if sealed.GetAlgorithm() != allowedAlgorithmAES256GCM {
		return nil, failure.Permanent(fmt.Errorf("disallowed seal algorithm %q", sealed.GetAlgorithm()))
	}
	if sealed.GetKekId() == "" || len(sealed.GetWrappedDek()) == 0 || len(sealed.GetCiphertext()) == 0 {
		return nil, failure.Permanent(fmt.Errorf("incomplete sealed_pii metadata"))
	}
	aad, err := messaging.BuildAAD(contract.GetEventId(), recpublic.EventTypePatientRegistered, recpublic.BoundedContext)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("build transit AAD: %w", err))
	}
	plaintext, err := envEngine.Open(ctx, envelope.SealedBlob{
		KEKID:      sealed.GetKekId(),
		WrappedDEK: sealed.GetWrappedDek(),
		Ciphertext: sealed.GetCiphertext(),
	}, aad)
	if err != nil {
		return nil, failure.Permanent(fmt.Errorf("open sealed_pii: %w", err))
	}
	var pii receventsv1.PatientPersonalData
	if err := proto.Unmarshal(plaintext, &pii); err != nil {
		return nil, failure.Permanent(fmt.Errorf("unmarshal patient personal data: %w", err))
	}
	return &pii, nil
}
