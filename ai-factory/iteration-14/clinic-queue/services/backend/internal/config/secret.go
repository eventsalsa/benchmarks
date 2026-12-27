// Package config loads and validates runtime application configuration from
// environment variables with redacted secret handling.
package config

import (
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

// Secret wraps sensitive configuration values so they are redacted when
// formatted or logged. Store Secret by value to prevent nil-pointer panics.
type Secret struct {
	value string
}

// NewSecret wraps raw without logging or modifying it.
func NewSecret(raw string) Secret {
	return Secret{value: raw}
}

// String implements fmt.Stringer.
func (Secret) String() string {
	return redactedValue
}

// GoString implements fmt.GoStringer.
func (Secret) GoString() string {
	return redactedValue
}

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value {
	return slog.StringValue(redactedValue)
}

// Expose returns the raw secret value. Call only at the wire or client boundary
// that requires it inside bootstrap or cmd entrypoints.
func (s Secret) Expose() string {
	return s.value
}

// IsEmpty reports whether the wrapped value is empty or whitespace-only.
func (s Secret) IsEmpty() bool {
	return strings.TrimSpace(s.value) == ""
}
