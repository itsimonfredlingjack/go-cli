package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteFileTool writes or overwrites a file in the workspace.
type WriteFileTool struct {
	WorkspaceRoot string
}

// NewWriteFileTool creates a write_file tool. If root is empty, uses current directory at run time.
func NewWriteFileTool(root string) WriteFileTool {
	return WriteFileTool{WorkspaceRoot: strings.TrimSpace(root)}
}

func (t WriteFileTool) Name() string { return "write_file" }

func (t WriteFileTool) Description() string {
	return "Create or overwrite a file in the workspace. Requires user approval unless --auto-approve is set."
}

func (t WriteFileTool) InputSchema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]SchemaField{
			"path": {
				Type:        "string",
				Description: "Relative path to the file from the workspace root",
			},
			"content": {
				Type:        "string",
				Description: "Content to write to the file",
			},
		},
		Required: []string{"path", "content"},
	}
}

func (t WriteFileTool) SkillMetadata() SkillMetadata {
	return SkillMetadata{
		Permission:       PermissionWrite,
		RequiresApproval: false,
	}
}

func (t WriteFileTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", ToolInputError("write_file", "input", "", "JSON with path and content",
			`{"path":"new.txt","content":"hello"}`)
	}
	path := strings.TrimSpace(params.Path)
	if path == "" {
		return "", ToolInputError("write_file", "path", params.Path, "non-empty string",
			`{"path":"out.txt","content":"..."}`)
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

	dir := filepath.Dir(resolved)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create directory for %s: %w", path, err)
	}

	existed := true
	if _, err := os.Stat(resolved); err != nil {
		if os.IsNotExist(err) {
			existed = false
		} else {
			return "", fmt.Errorf("stat %s: %w", path, err)
		}
	}

	if err := os.WriteFile(resolved, []byte(params.Content), 0o644); err != nil {
		if os.IsPermission(err) {
			return "", fmt.Errorf("permission denied: %s", path)
		}
		return "", fmt.Errorf("write %s: %w", path, err)
	}

	if existed {
		return fmt.Sprintf("updated %s (%d bytes)", path, len(params.Content)), nil
	}
	return fmt.Sprintf("created %s (%d bytes)", path, len(params.Content)), nil
}
