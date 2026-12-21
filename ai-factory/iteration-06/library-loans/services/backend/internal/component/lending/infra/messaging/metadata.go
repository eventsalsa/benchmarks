package messaging

import (
	"context"
	"maps"
)

type metadataContextKey struct{}

func WithMessageMetadata(ctx context.Context, metadata map[string]string) context.Context {
	if len(metadata) == 0 {
		return ctx
	}
	return context.WithValue(ctx, metadataContextKey{}, maps.Clone(metadata))
}

func MessageMetadataFromContext(ctx context.Context) map[string]string {
	metadata, _ := ctx.Value(metadataContextKey{}).(map[string]string)
	if len(metadata) == 0 {
		return nil
	}
	return maps.Clone(metadata)
}
