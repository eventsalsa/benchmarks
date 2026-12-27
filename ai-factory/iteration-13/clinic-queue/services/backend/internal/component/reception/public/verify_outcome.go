package public

import "context"

type verifyOutcomeKey struct{}

// VerifyOutcome records whether a single VerifyKioskCredential invocation matched its secret.
type VerifyOutcome struct {
	Matched bool
}

// WithVerifyOutcome attaches a per-request VerifyOutcome slot to ctx.
func WithVerifyOutcome(ctx context.Context) (context.Context, *VerifyOutcome) {
	out := &VerifyOutcome{}
	return context.WithValue(ctx, verifyOutcomeKey{}, out), out
}

// SetVerifyOutcome records the verification result in ctx when a slot is present.
func SetVerifyOutcome(ctx context.Context, matched bool) {
	if ctx == nil {
		return
	}
	if out, ok := ctx.Value(verifyOutcomeKey{}).(*VerifyOutcome); ok && out != nil {
		out.Matched = matched
	}
}
