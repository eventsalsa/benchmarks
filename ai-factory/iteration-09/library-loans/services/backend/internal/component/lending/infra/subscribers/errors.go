package subscribers

import "errors"

// ErrPermanent marks malformed or non-retryable internal messages.
var ErrPermanent = errors.New("permanent message error")
