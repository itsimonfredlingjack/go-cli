package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ListDirTool lists files and directories in the workspace.
type ListDirTool struct {
	WorkspaceRoot string
}

// NewListDirTool creates a list_dir tool.
func NewListDirTool(root string) ListDirTool {
	return ListDirTool{WorkspaceRoot: strings.TrimSpace(root)}
}

func (t ListDirTool) Name() string { return "list_dir" }

func (t ListDirTool) Description() string {
	return "List files and directories. Path is relative to workspace root. Use for repo navigation."
}

func (t ListDirTool) InputSchema() ParameterSchema {
	return ParameterSchema{
		Type: "object",
		Properties: map[string]SchemaField{
			"path": {
				Type:        "string",
				Description: "Directory path (default: \".\" for workspace root)",
			},
		},
		Required: []string{},
	}
}

func (t ListDirTool) SkillMetadata() SkillMetadata {
	return SkillMetadata{
		Permission:       PermissionReadOnly,
		RequiresApproval: false,
	}
}

func (t ListDirTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal([]byte(input), &params)
	path := strings.TrimSpace(params.Path)
	if path == "" {
		path = "."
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

	entries, err := os.ReadDir(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("directory not found: %s", path)
		}
		return "", fmt.Errorf("list %s: %w", path, err)
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		prefix := " "
		if e.IsDir() {
			prefix = "d"
		}
		names = append(names, prefix+" "+e.Name())
	}
	sort.Strings(names)
	return strings.Join(names, "\n"), nil
}
