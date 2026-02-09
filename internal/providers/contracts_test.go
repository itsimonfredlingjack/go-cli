package providers

import (
	"context"
	"errors"
	"testing"
)

func TestWhenErrorIsMarkedTransientItShouldClassifyAsTransient(t *testing.T) {
	err := MarkTransient(errors.New("temporary"))
	if ClassifyError(err) != RetryClassTransient {
		t.Fatalf("expected transient retry class")
	}
}

func TestWhenErrorIsMarkedPermanentItShouldClassifyAsPermanent(t *testing.T) {
	err := MarkPermanent(errors.New("fatal"))
	if ClassifyError(err) != RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenErrorIsMarkedAuthItShouldClassifyAsPermanent(t *testing.T) {
	err := MarkAuth(errors.New("bad token"))
	if ClassifyError(err) != RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenErrorIsMarkedRateLimitedItShouldClassifyAsTransient(t *testing.T) {
	err := MarkRateLimited(errors.New("too many requests"))
	if ClassifyError(err) != RetryClassTransient {
		t.Fatalf("expected transient retry class")
	}
}

func TestWhenContextDeadlineExceededItShouldClassifyAsTransient(t *testing.T) {
	if ClassifyError(context.DeadlineExceeded) != RetryClassTransient {
		t.Fatalf("expected transient retry class for deadline exceeded")
	}
}
