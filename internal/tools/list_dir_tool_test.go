package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhenListDirListsWorkspaceRootItShouldReturnEntries(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644)
	_ = os.Mkdir(filepath.Join(dir, "sub"), 0o755)

	tool := NewListDirTool(dir)
	out, err := tool.Run(context.Background(), `{}`)
	if err != nil {
		t.Fatalf("list_dir: %v", err)
	}
	if !strings.Contains(out, " a.txt") {
		t.Errorf("expected a.txt, got %q", out)
	}
	if !strings.Contains(out, "d sub") {
		t.Errorf("expected sub dir, got %q", out)
	}
}

func TestWhenListDirPathIsOutsideWorkspaceItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewListDirTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"../../../etc"}`)
	if err == nil {
		t.Fatalf("expected error for path traversal")
	}
	if !strings.Contains(err.Error(), "outside workspace") {
		t.Fatalf("expected 'outside workspace' in error, got %v", err)
	}
}

func TestWhenListDirPathDoesNotExistItShouldReturnError(t *testing.T) {
	dir := t.TempDir()
	tool := NewListDirTool(dir)

	_, err := tool.Run(context.Background(), `{"path":"nonexistent"}`)
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected 'not found' in error, got %v", err)
	}
}
