package providers

import (
	"context"
	"errors"
	"net"
)

// RetryClass describes whether an error can be retried safely.
type RetryClass string

const (
	RetryClassNone      RetryClass = "none"
	RetryClassTransient RetryClass = "transient"
	RetryClassPermanent RetryClass = "permanent"
)

var (
	// ErrTransient marks provider failures that can be retried safely.
	ErrTransient = errors.New("provider transient error")
	// ErrPermanent marks provider failures that should not be retried.
	ErrPermanent = errors.New("provider permanent error")
	// ErrRateLimited marks provider throttling responses.
	ErrRateLimited = errors.New("provider rate limited")
	// ErrAuth marks authentication and authorization failures.
	ErrAuth = errors.New("provider auth error")
	// ErrUnavailable marks upstream availability failures.
	ErrUnavailable = errors.New("provider unavailable")
	// ErrTimeout marks provider timeout failures.
	ErrTimeout = errors.New("provider timeout")
)

type taggedError struct {
	tag error
	err error
}

func (e taggedError) Error() string {
	if e.err == nil {
		return e.tag.Error()
	}
	return e.err.Error()
}

func (e taggedError) Unwrap() error { return e.err }

func (e taggedError) Is(target error) bool { return target == e.tag }

// MarkTransient wraps an error as retryable.
func MarkTransient(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrTransient, err: err}
}

// MarkPermanent wraps an error as non-retryable.
func MarkPermanent(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrPermanent, err: err}
}

// MarkRateLimited wraps an error as provider throttling.
func MarkRateLimited(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrRateLimited, err: err}
}

// MarkAuth wraps an error as provider auth failure.
func MarkAuth(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrAuth, err: err}
}

// MarkUnavailable wraps an error as provider unavailable.
func MarkUnavailable(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrUnavailable, err: err}
}

// MarkTimeout wraps an error as provider timeout.
func MarkTimeout(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrTimeout, err: err}
}

// ClassifyError classifies provider failures for retry policy.
func ClassifyError(err error) RetryClass {
	if err == nil {
		return RetryClassNone
	}

	if errors.Is(err, ErrAuth) || errors.Is(err, ErrPermanent) {
		return RetryClassPermanent
	}
	if errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) || errors.Is(err, ErrTransient) {
		return RetryClassTransient
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return RetryClassTransient
	}

	var netErr net.Error
	if errors.As(err, &netErr) && (netErr.Timeout() || netErr.Temporary()) {
		return RetryClassTransient
	}

	return RetryClassPermanent
}
