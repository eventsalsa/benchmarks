package persistence

import (
	"context"
	"encoding/json"

	"eventsalsa.dev/store"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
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
	profileEncode := func(context.Context, struct{}, string, string, eventsv1.ConsultationPatientRegistered, string) (json.RawMessage, error) {
		return json.RawMessage(`""`), nil
	}
	recordedEncode := func(context.Context, struct{}, string, string, eventsv1.ConsultationRecorded, string) (json.RawMessage, error) {
		return json.RawMessage(`""`), nil
	}
	profileField := FieldCodec[struct{}, eventsv1.ConsultationPatientRegistered, string]{Encode: profileEncode, Decode: noopDecode}
	recordedField := FieldCodec[struct{}, eventsv1.ConsultationRecorded, string]{Encode: recordedEncode, Decode: noopDecode}
	generated, err := NewCodec[struct{}](CustomCodecs[struct{}]{
		ConsultationPatientRegisteredV1FullName:    profileField,
		ConsultationPatientRegisteredV1DateOfBirth: profileField,
		ConsultationPatientRegisteredV1Email:       profileField,
		ConsultationPatientRegisteredV1Phone:       profileField,
		ConsultationRecordedV1Notes:                recordedField,
		ConsultationRecordedV1Diagnosis:            recordedField,
	})
	if err != nil {
		return nil, err
	}
	return &RedactedCodec{generated: generated}, nil
}

func (c *RedactedCodec) DecodeOne(ctx context.Context, pe store.PersistedEvent) (any, error) {
	return c.generated.Decode(ctx, struct{}{}, pe)
}
