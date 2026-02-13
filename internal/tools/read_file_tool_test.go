package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenReadFileReadsExistingFileItShouldReturnContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	content := "hello world"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := NewReadFileTool(dir)
	out, err := tool.Run(context.Background(), `{"path":"test.txt"}`)
	if err != nil {
		t.Fatalf("read_file: %v", err)
	}
	if out != content {
		t.Fatalf("expected %q, got %q", content, out)
	}
}

func TestWhenReadFilePathIsOutsideWorkspaceItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewReadFileTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"../../../etc/passwd"}`)
	if err == nil {
		t.Fatalf("expected error for path traversal")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}

func TestWhenReadFilePathIsParentDirItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewReadFileTool(dir)

	_, err := tool.Run(context.Background(), `{"path":".."}`)
	if err == nil {
		t.Fatalf("expected error for parent path")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}

func TestWhenReadFilePathDoesNotExistItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewReadFileTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"nonexistent.txt"}`)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected 'not found' in error, got %v", err)
	}
}
