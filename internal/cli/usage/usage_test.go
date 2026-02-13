package usage

import (
	"errors"
	"testing"

	"github.com/codegentic/codegentic/internal/cli/validation"
)

func TestWhenErrorIsValidationErrorItShouldBeUsageError(t *testing.T) {
	err := &validation.ValidationError{Message: "invalid --timeout"}
	if !IsUsageError(err) {
		t.Fatalf("expected ValidationError to be usage error")
	}
}

func TestWhenErrorIsDecodeErrorItShouldBeUsageError(t *testing.T) {
	err := &validation.DecodeError{Message: "decode input", Err: errors.New("unknown field")}
	if !IsUsageError(err) {
		t.Fatalf("expected DecodeError to be usage error")
	}
}

func TestWhenErrorMatchesCobraPatternItShouldBeUsageError(t *testing.T) {
	for _, msg := range []string{
		"unknown command foo",
		"unknown flag: --bad",
		"required flag(s) \"config\" not set",
	} {
		if !IsUsageError(errors.New(msg)) {
			t.Fatalf("expected %q to be usage error", msg)
		}
	}
}

func TestWhenErrorIsGenericItShouldNotBeUsageError(t *testing.T) {
	if IsUsageError(errors.New("something went wrong")) {
		t.Fatalf("expected generic error not to be usage error")
	}
}
