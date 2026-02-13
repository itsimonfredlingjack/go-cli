package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const maxReadSize = 1 << 20 // 1 MiB

// ReadFileTool reads file contents from the workspace.
type ReadFileTool struct {
	WorkspaceRoot string
}

// NewReadFileTool creates a read_file tool. If root is empty, uses current directory at run time.
func NewReadFileTool(root string) ReadFileTool {
	return ReadFileTool{WorkspaceRoot: strings.TrimSpace(root)}
}

func (t ReadFileTool) Name() string { return "read_file" }

func (t ReadFileTool) Description() string {
	return "Read the contents of a file from the workspace. Path is relative to the project root."
}

func (t ReadFileTool) InputSchema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]SchemaField{
			"path": {
				Type:        "string",
				Description: "Relative path to the file from the workspace root",
			},
		},
		Required: []string{"path"},
	}
}

func (t ReadFileTool) SkillMetadata() SkillMetadata {
	return SkillMetadata{
		Permission:       PermissionReadOnly,
		RequiresApproval: false,
	}
}

func (t ReadFileTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", ToolInputError("read_file", "input", "", "JSON with path", `{"path":"src/main.go"}`)
	}
	path := strings.TrimSpace(params.Path)
	if path == "" {
		return "", ToolInputError("read_file", "path", params.Path, "non-empty string", `{"path":"README.md"}`)
	}

	root := t.WorkspaceRoot
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("cannot resolve workspace: %w", err)
		}
		root = wd
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("invalid workspace root: %w", err)
	}

	resolved, err := resolveWithinWorkspace(root, path)
	if err != nil {
		return "", err
	}

	info, err := os.Stat(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("file not found: %s", path)
		}
		if os.IsPermission(err) {
			return "", fmt.Errorf("permission denied: %s", path)
		}
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory, not a file: %s", path)
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		if os.IsPermission(err) {
			return "", fmt.Errorf("permission denied: %s", path)
		}
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	if len(data) > maxReadSize {
		return fmt.Sprintf("[truncated at %d bytes]\n%s", maxReadSize, string(data[:maxReadSize])), nil
	}

	return string(data), nil
}

// resolveWithinWorkspace ensures path stays inside root and returns the resolved absolute path.
func resolveWithinWorkspace(root, path string) (string, error) {
	clean := filepath.Clean(filepath.Join(root, path))
	abs, err := filepath.Abs(clean)
	if err != nil {
		return "", fmt.Errorf("invalid path: %w", err)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}
	if strings.HasPrefix(rel, "..") || rel == ".." {
		return "", fmt.Errorf("path outside workspace: %s", path)
	}
	return abs, nil
}
