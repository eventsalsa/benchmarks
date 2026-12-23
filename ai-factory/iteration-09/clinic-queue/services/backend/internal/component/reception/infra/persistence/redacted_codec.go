package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/store"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

// RedactedCodec decodes persisted events into concrete domain types without
// opening encrypted fields or consulting encryption_keys.
type RedactedCodec struct {
	generated *Codec[struct{}]
}

func NewRedactedCodec() (*RedactedCodec, error) {
	noopDecode := func(context.Context, struct{}, store.PersistedEvent, json.RawMessage) (string, error) {
		return "", nil
	}
	noopEncode := func(context.Context, struct{}, string, string, eventsv1.PatientRegistered, string) (json.RawMessage, error) {
		return json.RawMessage(`""`), nil
	}
	codec := FieldCodec[struct{}, eventsv1.PatientRegistered, string]{Encode: noopEncode, Decode: noopDecode}
	generated, err := NewCodec[struct{}](CustomCodecs[struct{}]{
		PatientRegisteredV1FullName:    codec,
		PatientRegisteredV1DateOfBirth: codec,
		PatientRegisteredV1Email:       codec,
		PatientRegisteredV1Phone:       codec,
	}, patientCalledUpcasters())
	if err != nil {
		return nil, err
	}
	return &RedactedCodec{generated: generated}, nil
}

func (c *RedactedCodec) DecodeOne(ctx context.Context, pe store.PersistedEvent) (any, error) {
	return c.generated.Decode(ctx, struct{}{}, pe)
}
