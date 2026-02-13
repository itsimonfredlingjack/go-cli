package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenGrepFindsMatchItShouldReturnResults(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "main.go")
	if err := os.WriteFile(p, []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := NewGrepTool(dir)
	out, err := tool.Run(context.Background(), `{"pattern":"func main"}`)
	if err != nil {
		t.Fatalf("grep: %v", err)
	}
	if !strings.Contains(out, "main.go") {
		t.Errorf("expected main.go in results, got %q", out)
	}
}

func TestWhenGrepPatternIsEmptyItShouldReturnToolInputError(t *testing.T) {
	dir := t.TempDir()
	tool := NewGrepTool(dir)

	_, err := tool.Run(context.Background(), `{"pattern":""}`)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "grep") || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("expected ToolInputError-style message, got: %v", err)
	}
}

func TestWhenGrepPathIsOutsideWorkspaceItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewGrepTool(dir)

	_, err := tool.Run(context.Background(), `{"pattern":"x","path":"../../../etc"}`)
	if err == nil {
		t.Fatalf("expected error for path traversal")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}

func TestWhenGrepWithGlobItShouldFilterFiles(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.go"), []byte("func foo()"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("func foo()"), 0o644)

	tool := NewGrepTool(dir)
	out, err := tool.Run(context.Background(), `{"pattern":"func foo","glob":"*.go"}`)
	if err != nil {
		t.Fatalf("grep: %v", err)
	}
	if !strings.Contains(out, "a.go") {
		t.Errorf("expected a.go in results, got %q", out)
	}
	if strings.Contains(out, "a.txt") {
		t.Errorf("a.txt should be excluded by glob, got %q", out)
	}
}
