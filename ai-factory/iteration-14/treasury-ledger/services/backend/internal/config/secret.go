package config

import (
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

// Secret wraps sensitive configuration material so it always formats and logs as [REDACTED].
// Store by value to avoid nil-pointer panics.
type Secret struct {
	value string
}

// NewSecret wraps raw without logging or modifying it.
func NewSecret(raw string) Secret {
	return Secret{value: raw}
}

// String implements fmt.Stringer.
func (Secret) String() string { return redactedValue }

// GoString implements fmt.GoStringer.
func (Secret) GoString() string { return redactedValue }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(redactedValue) }

// Expose returns the raw value strictly for bootstrap wiring boundaries.
func (s Secret) Expose() string { return s.value }

// IsEmpty reports whether the secret value is empty or whitespace-only.
func (s Secret) IsEmpty() bool { return strings.TrimSpace(s.value) == "" }
