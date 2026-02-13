package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

func TestWhenDoctorRunsInMockModeItShouldOutputCoreReady(t *testing.T) {
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	oldWD, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	_ = os.Chdir(tempDir)

	var out bytes.Buffer
	exitCode := run(context.Background(), []string{"doctor"}, &out, &out)

	if exitCode != 0 {
		t.Fatalf("expected exit 0, got %d", exitCode)
	}
	text := out.String()
	if !strings.Contains(text, "Core: Ready") {
		t.Fatalf("expected 'Core: Ready', got %q", text)
	}
	if !strings.Contains(text, "External providers: Optional") {
		t.Fatalf("expected 'External providers: Optional', got %q", text)
	}
	if !strings.Contains(text, "Provider: mock") {
		t.Fatalf("expected 'Provider: mock', got %q", text)
	}
	if !strings.Contains(text, "Verdict: Ready") {
		t.Fatalf("expected 'Verdict: Ready', got %q", text)
	}
	if !strings.Contains(text, "Skills") {
		t.Fatalf("expected Skills section, got %q", text)
	}
}

func TestWhenValidationFailsItShouldShowExampleAndSeeHelp(t *testing.T) {
	tempDir := t.TempDir()
	os.Setenv("HOME", tempDir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	oldWD, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	_ = os.Chdir(tempDir)

	var stderr bytes.Buffer
	exitCode := run(context.Background(), []string{"chat", "--timeout", "x"}, nil, &stderr)

	if exitCode != 2 {
		t.Fatalf("expected exit 2, got %d", exitCode)
	}
	text := stderr.String()
	if !strings.Contains(text, "Invalid") {
		t.Fatalf("expected 'Invalid', got %q", text)
	}
	if !strings.Contains(text, "--timeout") {
		t.Fatalf("expected '--timeout', got %q", text)
	}
	if !strings.Contains(text, "Example:") {
		t.Fatalf("expected 'Example:', got %q", text)
	}
	if !strings.Contains(text, "See:") {
		t.Fatalf("expected 'See:', got %q", text)
	}
}
