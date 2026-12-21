package messaging

import "errors"

// ErrPermanentMessage marks a non-retryable contract decode or validation
// failure that must be routed directly to the poison queue.
var ErrPermanentMessage = errors.New("messaging: permanent message failure")
