package messaging

import (
	"errors"
)

type permanentError struct {
	err error
}

func (e *permanentError) Error() string {
	return e.err.Error()
}

func (e *permanentError) Unwrap() error {
	return e.err
}

func (e *permanentError) Permanent() bool {
	return true
}

// Permanent marks err as non-retryable contract, decode, or decryption failure.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	if IsPermanent(err) {
		return err
	}
	return &permanentError{err: err}
}

// IsPermanent reports whether err or any wrapped error is marked permanent.
func IsPermanent(err error) bool {
	var marker interface{ Permanent() bool }
	return errors.As(err, &marker) && marker.Permanent()
}
