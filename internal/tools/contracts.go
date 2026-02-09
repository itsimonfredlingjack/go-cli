package tools

import (
	"context"
	"errors"
)

// RetryClass describes whether a tool error can be retried safely.
type RetryClass string

const (
	RetryClassNone      RetryClass = "none"
	RetryClassTransient RetryClass = "transient"
	RetryClassPermanent RetryClass = "permanent"
)

var (
	// ErrInvalidInput marks non-retryable tool input failures.
	ErrInvalidInput = errors.New("tool invalid input")
	// ErrUnavailable marks retryable tool backend failures.
	ErrUnavailable = errors.New("tool unavailable")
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

// MarkInvalidInput wraps a non-retryable tool error.
func MarkInvalidInput(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrInvalidInput, err: err}
}

// MarkUnavailable wraps a retryable tool error.
func MarkUnavailable(err error) error {
	if err == nil {
		return nil
	}
	return taggedError{tag: ErrUnavailable, err: err}
}

// ClassifyError classifies tool failures for retry policy.
func ClassifyError(err error) RetryClass {
	if err == nil {
		return RetryClassNone
	}
	if errors.Is(err, ErrInvalidInput) {
		return RetryClassPermanent
	}
	if errors.Is(err, ErrUnavailable) {
		return RetryClassTransient
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return RetryClassTransient
	}

	return RetryClassPermanent
}
