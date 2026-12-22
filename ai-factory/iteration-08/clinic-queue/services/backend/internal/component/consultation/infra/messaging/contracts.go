package messaging

import (
	"fmt"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill/message"
)

// ProducerBC identifies the reception producer that seals cross-context contracts.
const ProducerBC = "reception"

// BuildReceptionAAD independently recomputes topic-independent AAD for a reception contract.
func BuildReceptionAAD(eventID, contractType string) ([]byte, error) {
	return cqrsmessaging.BuildAAD(eventID, contractType, ProducerBC)
}

// ParseOuterMetadata validates canonical headers and explicitly requires outer encryption mode none.
func ParseOuterMetadata(metadata message.Metadata) (cqrsmessaging.Envelope, error) {
	encryption, ok := metadata[cqrsmessaging.MetaEncryption]
	if !ok {
		return cqrsmessaging.Envelope{}, fmt.Errorf(
			"outer message metadata is missing %s; expected %q",
			cqrsmessaging.MetaEncryption,
			cqrsmessaging.EncryptionNone,
		)
	}
	if encryption != string(cqrsmessaging.EncryptionNone) {
		return cqrsmessaging.Envelope{}, fmt.Errorf(
			"outer message encryption must be none for SealedPayload contracts, got %q",
			encryption,
		)
	}
	envelope, err := cqrsmessaging.ParseFromMap(map[string]string(metadata))
	if err != nil {
		return cqrsmessaging.Envelope{}, fmt.Errorf("parse outer message metadata: %w", err)
	}
	if envelope.Encryption != cqrsmessaging.EncryptionNone {
		return cqrsmessaging.Envelope{}, fmt.Errorf(
			"outer message encryption must be none for SealedPayload contracts, got %q",
			envelope.Encryption,
		)
	}
	return envelope, nil
}

// ValidateContractMetadata checks outer canonical metadata against the decoded Protobuf contract.
func ValidateContractMetadata(
	outer cqrsmessaging.Envelope,
	contractType, eventID string,
) error {
	if outer.Type != contractType {
		return fmt.Errorf(
			"outer metadata type %q does not match contract type %q",
			outer.Type, contractType,
		)
	}
	if outer.BC != ProducerBC {
		return fmt.Errorf(
			"outer metadata bc %q does not match producer %q",
			outer.BC, ProducerBC,
		)
	}
	if outer.EventID != eventID {
		return fmt.Errorf(
			"outer metadata event_id %q does not match contract event_id %q",
			outer.EventID, eventID,
		)
	}
	return nil
}
