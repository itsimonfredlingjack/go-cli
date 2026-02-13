package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EditFileTool applies a search-replace edit to a file.
type EditFileTool struct {
	WorkspaceRoot string
}

// NewEditFileTool creates an edit_file tool.
func NewEditFileTool(root string) EditFileTool {
	return EditFileTool{WorkspaceRoot: strings.TrimSpace(root)}
}

func (t EditFileTool) Name() string { return "edit_file" }

func (t EditFileTool) Description() string {
	return "Apply a small search-replace edit to a file. Safer than overwriting. Requires approval unless --auto-approve."
}

func (t EditFileTool) InputSchema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]SchemaField{
			"path": {
				Type:        "string",
				Description: "Relative path to the file",
			},
			"old_string": {
				Type:        "string",
				Description: "Exact substring to replace (must match)",
			},
			"new_string": {
				Type:        "string",
				Description: "Replacement text",
			},
		},
		Required: []string{"path", "old_string", "new_string"},
	}
}

func (t EditFileTool) SkillMetadata() SkillMetadata {
	return SkillMetadata{
		Permission:       PermissionWrite,
		RequiresApproval: false,
	}
}

func (t EditFileTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Path      string `json:"path"`
		OldString string `json:"old_string"`
		NewString string `json:"new_string"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", ToolInputError("edit_file", "input", "", "JSON with path, old_string, new_string",
			`{"path":"file.go","old_string":"foo","new_string":"bar"}`)
	}
	path := strings.TrimSpace(params.Path)
	if path == "" {
		return "", ToolInputError("edit_file", "path", params.Path, "non-empty string",
			`{"path":"src/main.go","old_string":"x","new_string":"y"}`)
	}
	if params.OldString == "" {
		return "", ToolInputError("edit_file", "old_string", "", "non-empty (exact match required)",
			`{"path":"f.go","old_string":"old line","new_string":"new line"}`)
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

	data, err := os.ReadFile(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("file not found: %s", path)
		}
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	content := string(data)
	if !strings.Contains(content, params.OldString) {
		return "", fmt.Errorf("old_string not found in %s (exact match required)", path)
	}

	newContent := strings.Replace(content, params.OldString, params.NewString, 1)
	if err := os.WriteFile(resolved, []byte(newContent), 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}

	return fmt.Sprintf("edited %s (1 replacement)", path), nil
}
