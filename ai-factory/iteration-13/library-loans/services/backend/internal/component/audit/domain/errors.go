// Package domain implements the pure audit aggregate and decision rules.
package domain

import "errors"

// ErrInvalidAuditInput indicates missing or invalid audit record input.
var ErrInvalidAuditInput = errors.New("audit: invalid audit input")
