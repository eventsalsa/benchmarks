package cqrs

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/snapshot"
)

func loadWithSnapshot[S any](
	ctx context.Context,
	tx pgx.Tx,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[S],
	streamType, streamID string,
	schemaVersion int,
	initial func(string) S,
) (state S, snapVer int64, err error) {
	if snapStore == nil || snapCodec == nil {
		return initial(streamID), 0, nil
	}
	snap, err := snapStore.Get(ctx, tx, streamType, streamID, schemaVersion)
	if err != nil {
		return initial(streamID), 0, fmt.Errorf("load snapshot %s/%s: %w", streamType, streamID, err)
	}
	if snap.StreamVersion == 0 {
		return initial(streamID), 0, nil
	}
	st, err := snapCodec.Decode(ctx, tx, snapshot.PayloadMeta{
		StreamType:    streamType,
		StreamID:      streamID,
		StreamVersion: snap.StreamVersion,
		SchemaVersion: snap.SchemaVersion,
	}, snap.Payload)
	if err != nil {
		return initial(streamID), 0, fmt.Errorf("decode snapshot %s/%s: %w", streamType, streamID, err)
	}
	return st, snap.StreamVersion, nil
}

func saveSnapshotIfDue[S any](
	ctx context.Context,
	tx pgx.Tx,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[S],
	policy snapshot.Policy,
	streamType, streamID string,
	schemaVersion int,
	versionAtLoad, snapVerAtLoad, appended int64,
	state S,
) error {
	if snapStore == nil || snapCodec == nil || policy == nil || appended == 0 {
		return nil
	}
	if !policy(versionAtLoad, snapVerAtLoad, appended) {
		return nil
	}
	newVer := versionAtLoad + appended
	meta := snapshot.PayloadMeta{
		StreamType:    streamType,
		StreamID:      streamID,
		StreamVersion: newVer,
		SchemaVersion: schemaVersion,
	}
	payload, err := snapCodec.Encode(ctx, tx, meta, state)
	if err != nil {
		return fmt.Errorf("encode snapshot %s/%s: %w", streamType, streamID, err)
	}
	return snapStore.Put(ctx, tx, &snapshot.Snapshot{
		StreamType:    streamType,
		StreamID:      streamID,
		StreamVersion: newVer,
		SchemaVersion: schemaVersion,
		Payload:       payload,
	})
}

func foldEvents[S any](state S, events []any, evolve func(S, any) S) S {
	for _, ev := range events {
		state = evolve(state, ev)
	}
	return state
}
