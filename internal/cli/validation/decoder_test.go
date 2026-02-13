package validation

import (
	"strings"
	"testing"

	"github.com/codegentic/codegentic/internal/cli/contracts"
)

func TestWhenChatTimeoutIsInvalidItShouldReturnValidationErrorWithActionableHint(t *testing.T) {
	decoder := NewDecoder()

	_, err := DecodeAndValidate[contracts.ChatInput](decoder, map[string]any{
		"prompt":  "hello",
		"timeout": "not-a-duration",
	})
	if err == nil {
		t.Fatalf("expected validation error")
	}
	if !strings.Contains(err.Error(), "Invalid") {
		t.Fatalf("expected human-readable validation message, got %v", err)
	}
	// Error must map to actual flag and give actionable suggestion, not raw tag
	if !strings.Contains(err.Error(), "--timeout") {
		t.Fatalf("expected --timeout flag in error, got %v", err)
	}
	if strings.Contains(err.Error(), "duration_gt_zero") {
		t.Fatalf("error must not expose raw tag duration_gt_zero")
	}
}

func TestWhenChatInputIsValidItShouldDecodeAndValidateSuccessfully(t *testing.T) {
	decoder := NewDecoder()

	input, err := DecodeAndValidate[contracts.ChatInput](decoder, map[string]any{
		"prompt":  "hello",
		"timeout": "5s",
	})
	if err != nil {
		t.Fatalf("expected no validation error, got %v", err)
	}
	if input.Prompt != "hello" {
		t.Fatalf("expected prompt hello, got %q", input.Prompt)
	}
	if input.Timeout != "5s" {
		t.Fatalf("expected timeout 5s, got %q", input.Timeout)
	}
}

func TestWhenInputContainsUnexpectedFieldItShouldReturnDecodeError(t *testing.T) {
	decoder := NewDecoder()

	_, err := DecodeAndValidate[contracts.GlobalInput](decoder, map[string]any{
		"config": "cfg.toml",
		"extra":  true,
	})
	if err == nil {
		t.Fatalf("expected decode error")
	}
	if !strings.Contains(err.Error(), "decode input") {
		t.Fatalf("expected decode input error, got %v", err)
	}
}
