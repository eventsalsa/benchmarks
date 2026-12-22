package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// CodecDeps is the explicit dependency bundle supplied to generated custom field codecs.
type CodecDeps struct {
	DB       eventsalsaenc.DBTX
	Keys     *Keys
	Sessions *SessionCache
}

func encodeRawField(value string) (json.RawMessage, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

func decodeRawField(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

func patientIDFromPersisted(pe store.PersistedEvent) (string, error) {
	var wire struct {
		PatientID string `json:"patient_id"`
	}
	if err := json.Unmarshal(pe.Payload, &wire); err != nil {
		return "", fmt.Errorf("decode patient_id from persisted event: %w", err)
	}
	if wire.PatientID == "" {
		return "", fmt.Errorf("persisted event %s is missing patient_id", pe.EventType)
	}
	return wire.PatientID, nil
}

func encodePatientField(
	ctx context.Context,
	dep CodecDeps,
	subjectID, field, plaintext string,
) (json.RawMessage, error) {
	encoded, err := dep.Keys.EncodeField(ctx, dep.DB, dep.Sessions, PatientKeyScope, subjectID, field, plaintext)
	if err != nil {
		return nil, err
	}
	return encodeRawField(encoded)
}

func decodePatientField(
	ctx context.Context,
	dep CodecDeps,
	pe store.PersistedEvent,
	raw json.RawMessage,
	field string,
) (string, error) {
	encoded, err := decodeRawField(raw)
	if err != nil {
		return "", err
	}
	subjectID, err := patientIDFromPersisted(pe)
	if err != nil {
		return "", err
	}
	return dep.Keys.DecodeField(ctx, dep.DB, dep.Sessions, PatientKeyScope, subjectID, field, encoded, false)
}

func encodeKioskField(
	ctx context.Context,
	dep CodecDeps,
	kioskID, token string,
) (json.RawMessage, error) {
	encoded, err := dep.Keys.EncodeField(ctx, dep.DB, dep.Sessions, KioskKeyScope, kioskID, "token", token)
	if err != nil {
		return nil, err
	}
	return encodeRawField(encoded)
}

func decodeKioskField(
	ctx context.Context,
	dep CodecDeps,
	pe store.PersistedEvent,
	raw json.RawMessage,
) (string, error) {
	encoded, err := decodeRawField(raw)
	if err != nil {
		return "", err
	}
	return dep.Keys.DecodeField(ctx, dep.DB, dep.Sessions, KioskKeyScope, pe.StreamID, "token", encoded, true)
}

func newCustomCodecs(_ *Keys) CustomCodecs[CodecDeps] {
	return CustomCodecs[CodecDeps]{
		PatientRegisteredV1FullName: FieldCodec[CodecDeps, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "full_name", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "full_name")
			},
		},
		PatientRegisteredV1ContactInfo: FieldCodec[CodecDeps, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "contact_info", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "contact_info")
			},
		},
		PatientContactUpdatedV1ContactInfo: FieldCodec[CodecDeps, v1.PatientContactUpdated, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientContactUpdated, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "contact_info", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "contact_info")
			},
		},
		PatientCheckedInV1DisplayName: FieldCodec[CodecDeps, v1.PatientCheckedIn, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientCheckedIn, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "display_name", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "display_name")
			},
		},
		PatientCheckedInV1Reason: FieldCodec[CodecDeps, v1.PatientCheckedIn, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientCheckedIn, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "reason", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "reason")
			},
		},
		PatientCalledV1DisplayName: FieldCodec[CodecDeps, v1.PatientCalled, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.PatientCalled, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "display_name", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "display_name")
			},
		},
		KioskTokenIssuedV1Token: FieldCodec[CodecDeps, v1.KioskTokenIssued, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.KioskTokenIssued, val string) (json.RawMessage, error) {
				return encodeKioskField(ctx, dep, ev.KioskID, val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodeKioskField(ctx, dep, pe, raw)
			},
		},
		KioskTokenRotatedV1Token: FieldCodec[CodecDeps, v1.KioskTokenRotated, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.KioskTokenRotated, val string) (json.RawMessage, error) {
				return encodeKioskField(ctx, dep, ev.KioskID, val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodeKioskField(ctx, dep, pe, raw)
			},
		},
	}
}
