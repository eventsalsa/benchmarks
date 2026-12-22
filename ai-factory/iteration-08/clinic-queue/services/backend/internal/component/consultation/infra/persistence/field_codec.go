package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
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
	return dep.Keys.DecodeField(ctx, dep.DB, dep.Sessions, PatientKeyScope, subjectID, field, encoded)
}

func newCustomCodecs(_ *Keys) CustomCodecs[CodecDeps] {
	return CustomCodecs[CodecDeps]{
		ConsultationStartedV1PatientDisplayName: FieldCodec[CodecDeps, v1.ConsultationStarted, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.ConsultationStarted, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "patient_display_name", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "patient_display_name")
			},
		},
		ClinicalNoteRecordedV1NoteText: FieldCodec[CodecDeps, v1.ClinicalNoteRecorded, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.ClinicalNoteRecorded, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "note_text", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "note_text")
			},
		},
		FollowUpScheduledV1Reason: FieldCodec[CodecDeps, v1.FollowUpScheduled, string]{
			Encode: func(ctx context.Context, dep CodecDeps, _ string, _ string, ev v1.FollowUpScheduled, val string) (json.RawMessage, error) {
				return encodePatientField(ctx, dep, ev.PatientID, "reason", val)
			},
			Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return decodePatientField(ctx, dep, pe, raw, "reason")
			},
		},
	}
}
