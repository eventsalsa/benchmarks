package shared

import "context"

type actorContextKey struct{}
type externalContextKey struct{}
type kioskCredentialContextKey struct{}

// KioskCredential is the verified kiosk identity attached by the edge ACL.
type KioskCredential struct {
	CredentialID string
	LocationID   string
}

// WithActor annotates a request context with the authenticated staff actor.
func WithActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

// ActorFromContext returns the authenticated staff actor attached to ctx.
func ActorFromContext(ctx context.Context) string {
	actor, _ := ctx.Value(actorContextKey{}).(string)
	return actor
}

// WithExternal annotates a request context with the external system identity.
func WithExternal(ctx context.Context, external string) context.Context {
	return context.WithValue(ctx, externalContextKey{}, external)
}

// ExternalFromContext returns the external system identity attached to ctx.
func ExternalFromContext(ctx context.Context) string {
	external, _ := ctx.Value(externalContextKey{}).(string)
	return external
}

// WithKioskCredential attaches a verified kiosk credential to the request context.
func WithKioskCredential(ctx context.Context, credential KioskCredential) context.Context {
	return context.WithValue(ctx, kioskCredentialContextKey{}, credential)
}

// KioskCredentialFromContext returns the verified kiosk credential attached to ctx.
func KioskCredentialFromContext(ctx context.Context) (KioskCredential, bool) {
	credential, ok := ctx.Value(kioskCredentialContextKey{}).(KioskCredential)
	return credential, ok
}
