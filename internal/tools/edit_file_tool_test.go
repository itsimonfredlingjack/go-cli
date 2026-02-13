package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenEditFileAppliesReplacementItShouldSucceed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	content := "hello world"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	tool := NewEditFileTool(dir)
	out, err := tool.Run(context.Background(), `{"path":"test.txt","old_string":"world","new_string":"there"}`)
	if err != nil {
		t.Fatalf("edit_file: %v", err)
	}
	if !strings.Contains(out, "edited") {
		t.Fatalf("expected 'edited', got %q", out)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "hello there" {
		t.Fatalf("expected 'hello there', got %q", data)
	}
}

func TestWhenEditFileOldStringNotFoundItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	tool := NewEditFileTool(dir)
	_, err := tool.Run(context.Background(), `{"path":"test.txt","old_string":"missing","new_string":"y"}`)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected 'not found', got %v", err)
	}
}
