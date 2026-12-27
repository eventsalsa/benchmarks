package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Application roles matching specs/reception and specs/consultations actors.
const (
	RoleReceptionist   = "receptionist"
	RoleKiosk          = "kiosk"
	RoleClinician      = "clinician"
	RolePrivacyOfficer = "privacy_officer"
)

// Sentinel authentication / authorization errors.
var (
	ErrUnauthenticated = errors.New("auth: unauthenticated")
	ErrForbidden       = errors.New("auth: forbidden")
	ErrInvalidConfig   = errors.New("auth: invalid verifier configuration")
)

// Principal represents a verified caller identity from an Ed25519 JWT.
type Principal struct {
	Subject string
	Role    string
	Actor   string
}

type principalContextKey struct{}

// WithPrincipal attaches principal to ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

// PrincipalFromContext extracts Principal from ctx.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	p, ok := ctx.Value(principalContextKey{}).(Principal)
	return p, ok
}

// ActorFromContext returns the canonical actor label for choreography/audit metadata.
func ActorFromContext(ctx context.Context) string {
	p, ok := PrincipalFromContext(ctx)
	if !ok {
		return ""
	}
	return p.Actor
}

type claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// Verifier verifies Ed25519 JWT Bearer tokens fail-closed.
type Verifier struct {
	publicKey ed25519.PublicKey
	issuer    string
	audience  string
}

// NewVerifier parses a PEM-encoded Ed25519 public key and validates issuer/audience.
func NewVerifier(publicKeyPEM, issuer, audience string) (*Verifier, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(publicKeyPEM)))
	if block == nil {
		return nil, fmt.Errorf("%w: invalid PEM block", ErrInvalidConfig)
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: parse public key: %w", ErrInvalidConfig, err)
	}
	edPub, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%w: public key must be Ed25519", ErrInvalidConfig)
	}
	iss := strings.TrimSpace(issuer)
	aud := strings.TrimSpace(audience)
	if iss == "" || aud == "" {
		return nil, fmt.Errorf("%w: issuer and audience are required", ErrInvalidConfig)
	}
	return &Verifier{
		publicKey: edPub,
		issuer:    iss,
		audience:  aud,
	}, nil
}

// Verify parses and validates tokenString using Ed25519 only.
func (v *Verifier) Verify(tokenString string) (Principal, error) {
	tokenString = strings.TrimSpace(tokenString)
	if tokenString == "" {
		return Principal{}, ErrUnauthenticated
	}
	var c claims
	tok, err := jwt.ParseWithClaims(
		tokenString,
		&c,
		func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodEdDSA {
				return nil, ErrUnauthenticated
			}
			return v.publicKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(5*time.Second),
	)
	if err != nil || !tok.Valid {
		return Principal{}, ErrUnauthenticated
	}
	sub := strings.TrimSpace(c.Subject)
	role := strings.TrimSpace(c.Role)
	if sub == "" || !isValidRole(role) {
		return Principal{}, ErrUnauthenticated
	}
	return Principal{
		Subject: sub,
		Role:    role,
		Actor:   roleToActor(role),
	}, nil
}

func isValidRole(role string) bool {
	switch role {
	case RoleReceptionist, RoleKiosk, RoleClinician, RolePrivacyOfficer:
		return true
	default:
		return false
	}
}

func roleToActor(role string) string {
	switch role {
	case RoleReceptionist:
		return "Receptionist"
	case RoleKiosk:
		return "Kiosk"
	case RoleClinician:
		return "Clinician"
	case RolePrivacyOfficer:
		return "PrivacyOfficer"
	default:
		return ""
	}
}
