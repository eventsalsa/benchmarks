// Package auth defines immutable authenticated caller primitives shared across delivery and tests.
package auth

import "context"

// Role represents a clinic-queue actor role authorized at the REST edge.
type Role string

const (
	// RoleReceptionist manages patient registration, queue check-in/cancel/no-show, and kiosk credentials.
	RoleReceptionist Role = "Receptionist"
	// RoleClinician calls patients and manages consultation lifecycles.
	RoleClinician Role = "Clinician"
	// RoleKiosk verifies kiosk credentials and checks patients in.
	RoleKiosk Role = "Kiosk"
	// RolePrivacyOfficer executes GDPR erasure and views redacted/summary records.
	RolePrivacyOfficer Role = "PrivacyOfficer"
)

// Principal represents an authenticated caller extracted from a verified JWT.
type Principal struct {
	Subject string
	Role    Role
}

type principalKey struct{}

// WithPrincipal attaches a verified Principal to ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFromContext retrieves the verified Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
