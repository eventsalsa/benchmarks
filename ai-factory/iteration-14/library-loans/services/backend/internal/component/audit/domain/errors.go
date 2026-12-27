package domain

import "errors"

// ErrInvalidAuditEntry indicates required audit entry fields are missing or invalid.
var ErrInvalidAuditEntry = errors.New("invalid audit entry")
