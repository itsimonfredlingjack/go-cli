package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestE2EMockOneShotSucceeds(t *testing.T) {
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	oldWD, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	_ = os.Chdir(tempDir)

	var stdout, stderr bytes.Buffer
	exitCode := run(context.Background(), []string{"chat", "--prompt", "hello"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d; stderr=%q", exitCode, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "hello") && !strings.Contains(out, "I heard") {
		t.Logf("mock may echo differently; stdout=%q", out)
	}
}

func TestE2ERealProviderFallbackToMockWhenNoKey(t *testing.T) {
	if os.Getenv("OPENAI_API_KEY") != "" {
		t.Skip("OPENAI_API_KEY is set; skipping (strict opt-in for real provider tests)")
	}

	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	oldWD, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	_ = os.Chdir(tempDir)

	var stdout, stderr bytes.Buffer
	exitCode := run(context.Background(), []string{"--provider", "openai", "chat", "--prompt", "hi"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("expected exit 0 (fallback to mock), got %d; stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "Using mock instead") {
		t.Fatalf("expected fallback message in stderr, got %q", stderr.String())
	}
}
