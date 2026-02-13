package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenVersionFlagIsRequestedItShouldPrintVersionAndExitZero(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"--version"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "codegentic") {
		t.Fatalf("expected version output, got %q", stdout.String())
	}
}

func TestWhenVersionCommandIsRequestedItShouldPrintVersionAndExitZero(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"version"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "codegentic") {
		t.Fatalf("expected version output, got %q", stdout.String())
	}
}

func TestWhenCompletionCommandTargetsSupportedShellsItShouldRenderScripts(t *testing.T) {
	cases := []struct {
		shell    string
		contains string
	}{
		{shell: "bash", contains: "__start_codegentic"},
		{shell: "zsh", contains: "#compdef codegentic"},
		{shell: "fish", contains: "complete -c codegentic"},
		{shell: "powershell", contains: "codegentic"},
	}

	for _, tc := range cases {
		var stdout bytes.Buffer
		var stderr bytes.Buffer

		exitCode := run(context.Background(), []string{"completion", tc.shell}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("expected exit code 0 for shell %s, got %d (stderr=%q)", tc.shell, exitCode, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.contains) {
			t.Fatalf("expected completion output for shell %s to contain %q, got %q", tc.shell, tc.contains, stdout.String())
		}
	}
}

func TestWhenCompletionCommandUsesUnsupportedShellItShouldReturnExitCodeTwo(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"completion", "tcsh"}, &stdout, &stderr)
	if exitCode != 2 {
		t.Fatalf("expected exit code 2, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "unsupported shell") {
		t.Fatalf("expected unsupported shell error, got %q", stderr.String())
	}
}

func TestWhenCompletionCommandOmitsShellItShouldReturnExitCodeTwo(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"completion"}, &stdout, &stderr)
	if exitCode != 2 {
		t.Fatalf("expected exit code 2, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "completion requires one shell argument") {
		t.Fatalf("expected missing shell guidance, got %q", stderr.String())
	}
}

func TestWhenPromptModeIsUsedItShouldRunSingleTurnWithoutTUI(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"chat", "--prompt", "hello"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "I heard: hello") {
		t.Fatalf("expected prompt output, got %q", stdout.String())
	}
}

func TestWhenConfigShowRunsItShouldPrintMergedConfig(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	userConfigDir := filepath.Join(tempDir, ".codegentic")
	if err := os.MkdirAll(userConfigDir, 0o755); err != nil {
		t.Fatalf("mkdir user config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userConfigDir, "config.toml"), []byte(`app_name = "MyApp"`), 0o600); err != nil {
		t.Fatalf("write user config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"config", "show"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr=%q)", exitCode, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, `app_name = "MyApp"`) {
		t.Fatalf("expected merged config output, got %q", output)
	}
	if !strings.Contains(output, "# source order") {
		t.Fatalf("expected source section, got %q", output)
	}
}

func TestWhenUnknownCommandIsUsedItShouldReturnExitCodeTwo(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"unknown"}, &stdout, &stderr)
	if exitCode != 2 {
		t.Fatalf("expected exit code 2, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("expected unknown command message, got %q", stderr.String())
	}
}

func TestWhenChatTimeoutIsInvalidItShouldReturnExitCodeTwo(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	exitCode := run(context.Background(), []string{"chat", "--timeout", "nope"}, &stdout, &stderr)
	if exitCode != 2 {
		t.Fatalf("expected exit code 2, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "--timeout") && !strings.Contains(stderr.String(), "Invalid") {
		t.Fatalf("expected validation error with flag hint, got %q", stderr.String())
	}
}

func TestWhenHelpAliasIsUsedItShouldPrintHelpAndExitZero(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"-h"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "Usage:") {
		t.Fatalf("expected usage output, got %q", stdout.String())
	}
}

func TestWhenNonMockProviderIsSelectedWithoutApiKeyItShouldFallbackToMock(t *testing.T) {
	if os.Getenv("OPENAI_API_KEY") != "" {
		t.Skip("OPENAI_API_KEY set; skipping")
	}
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(context.Background(), []string{"--provider", "openai", "chat", "--prompt", "hello"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit 0 (fallback to mock), got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "Using mock instead") {
		t.Fatalf("expected fallback message, got %q", stderr.String())
	}
}
