package http

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"
)

const (
	RoleLibrarian = "librarian"
	RolePatron    = "patron"
)

var (
	errInvalidToken = errors.New("invalid bearer token")
	errExpiredToken = errors.New("expired bearer token")
)

// Principal identifies an authenticated caller.
type Principal struct {
	Subject string
	Role    string
}

type tokenClaims struct {
	Subject string `json:"sub"`
	Role    string `json:"role"`
	Issued  int64  `json:"iat"`
	Expires int64  `json:"exp"`
}

type principalContextKey struct{}

func withPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the authenticated principal stored by AuthMiddleware.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

// ActorFromContext maps an authenticated principal onto the spec actor name.
func ActorFromContext(ctx context.Context) string {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return ""
	}
	switch principal.Role {
	case RoleLibrarian:
		return "Librarian"
	case RolePatron:
		return "Patron"
	default:
		return ""
	}
}

// SignToken mints a real HMAC-SHA256 signed bearer token.
func SignToken(secret []byte, subject, role string, now time.Time, ttl time.Duration) (string, error) {
	if len(secret) == 0 {
		return "", errors.New("empty hmac secret")
	}
	if err := validatePrincipal(subject, role); err != nil {
		return "", err
	}
	claims := tokenClaims{
		Subject: subject,
		Role:    role,
		Issued:  now.Unix(),
		Expires: now.Add(ttl).Unix(),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	signature := signPayload(secret, encodedPayload)
	return encodedPayload + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// VerifyToken verifies a bearer token's HMAC-SHA256 signature, expiry, and claims.
func VerifyToken(secret []byte, token string, now time.Time) (Principal, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return Principal{}, errInvalidToken
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Principal{}, errInvalidToken
	}
	expected := signPayload(secret, parts[0])
	if !hmac.Equal(signature, expected) {
		return Principal{}, errInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Principal{}, errInvalidToken
	}
	var claims tokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Principal{}, errInvalidToken
	}
	if claims.Expires <= now.Unix() {
		return Principal{}, errExpiredToken
	}
	if err := validatePrincipal(claims.Subject, claims.Role); err != nil {
		return Principal{}, errInvalidToken
	}
	return Principal{Subject: claims.Subject, Role: claims.Role}, nil
}

func validatePrincipal(subject, role string) error {
	if subject == "" {
		return errInvalidToken
	}
	parsed, err := uuid.Parse(subject)
	if err != nil || parsed == uuid.Nil() {
		return errInvalidToken
	}
	if role != RoleLibrarian && role != RolePatron {
		return errInvalidToken
	}
	return nil
}

func signPayload(secret []byte, encodedPayload string) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}

// AuthMiddleware requires a valid Authorization: Bearer token on every request.
func AuthMiddleware(secret []byte, clock func() time.Time) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := strings.TrimSpace(r.Header.Get("Authorization"))
			if !strings.HasPrefix(header, "Bearer ") {
				writeError(w, http.StatusUnauthorized, "missing bearer token")
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			principal, err := VerifyToken(secret, token, clock())
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal)))
		})
	}
}
