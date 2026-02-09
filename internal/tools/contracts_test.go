package tools

import (
	"errors"
	"testing"
)

func TestWhenErrorIsMarkedUnavailableItShouldClassifyAsTransient(t *testing.T) {
	err := MarkUnavailable(errors.New("backend down"))
	if ClassifyError(err) != RetryClassTransient {
		t.Fatalf("expected transient retry class")
	}
}

func TestWhenErrorIsMarkedInvalidInputItShouldClassifyAsPermanent(t *testing.T) {
	err := MarkInvalidInput(errors.New("bad input"))
	if ClassifyError(err) != RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}
