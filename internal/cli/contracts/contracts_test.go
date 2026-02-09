package contracts

import "testing"

func TestWhenSanitizingFreeformTextItShouldRemoveUnsafeControlRunes(t *testing.T) {
	input := " \x00hello\x1f,\nworld\t!\x7f "

	got := SanitizeFreeformText(input)

	want := "hello,\nworld\t!"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestWhenSanitizingFreeformTextItShouldPreserveSafeText(t *testing.T) {
	input := "line one\nline two\tvalue"

	got := SanitizeFreeformText(input)

	if got != input {
		t.Fatalf("expected unchanged text %q, got %q", input, got)
	}
}

func TestWhenChatInputIsNormalizedItShouldSanitizePromptAndTrimTimeout(t *testing.T) {
	input := ChatInput{
		Prompt:  "  hi\x00 there  ",
		Timeout: " 5s ",
	}

	got := input.Normalize()

	if got.Prompt != "hi there" {
		t.Fatalf("expected sanitized prompt, got %q", got.Prompt)
	}
	if got.Timeout != "5s" {
		t.Fatalf("expected trimmed timeout, got %q", got.Timeout)
	}
}
