package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenWriteFileCreatesNewFileItShouldSucceed(t *testing.T) {
	dir := t.TempDir()
	tool := NewWriteFileTool(dir)

	out, err := tool.Run(context.Background(), `{"path":"new.txt","content":"hello"}`)
	if err != nil {
		t.Fatalf("write_file: %v", err)
	}
	if !strings.Contains(out, "created") {
		t.Fatalf("expected 'created' in output, got %q", out)
	}

	data, err := os.ReadFile(filepath.Join(dir, "new.txt"))
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("expected content hello, got %q", data)
	}
}

func TestWhenWriteFilePathIsOutsideWorkspaceItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewWriteFileTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"../../../etc/passwd","content":"x"}`)
	if err == nil {
		t.Fatalf("expected error for path traversal")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}

func TestWhenWriteFilePathIsParentDirItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewWriteFileTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"../other.txt","content":"x"}`)
	if err == nil {
		t.Fatalf("expected error for path outside workspace")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}
