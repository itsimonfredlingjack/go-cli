package skills

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/codegentic/codegentic/internal/tools"
)

// ExecTool runs an external script/binary defined in a manifest.
type ExecTool struct {
	Manifest tools.Manifest
	BaseDir  string
}

func (e ExecTool) Name() string {
	return strings.TrimSpace(e.Manifest.Name)
}

func (e ExecTool) Description() string {
	return strings.TrimSpace(e.Manifest.Description)
}

func (e ExecTool) InputSchema() tools.ParameterSchema {
	if e.Manifest.InputSchema != nil {
		return *e.Manifest.InputSchema
	}
	return tools.ParameterSchema{
		Type:       "object",
		Properties: map[string]tools.SchemaField{},
	}
}

func (e ExecTool) SkillMetadata() tools.SkillMetadata {
	return tools.SkillMetadata{
		Permission:       tools.PermissionFromManifest(e.Manifest),
		RequiresApproval: e.Manifest.RequiresApproval,
	}
}

func (e ExecTool) Run(ctx context.Context, input string) (string, error) {
	entrypoint := strings.TrimSpace(e.Manifest.Entrypoint)
	if entrypoint == "" {
		return "", fmt.Errorf("skill %s has no entrypoint", e.Manifest.Name)
	}
	path := entrypoint
	if !filepath.IsAbs(path) && e.BaseDir != "" {
		path = filepath.Join(e.BaseDir, entrypoint)
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("entrypoint %s: %w", path, err)
	}
	args := append(e.Manifest.Args, input)
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = e.BaseDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("exec %s: %w", path, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// ManifestToTool converts a manifest to a Tool. Uses ExecTool when Entrypoint is set.
func ManifestToTool(m tools.Manifest, baseDir string) (tools.Tool, error) {
	if strings.TrimSpace(m.Name) == "" {
		return nil, fmt.Errorf("manifest name must not be empty")
	}
	if strings.TrimSpace(m.Entrypoint) != "" {
		return ExecTool{Manifest: m, BaseDir: baseDir}, nil
	}
	return nil, fmt.Errorf("manifest %s has no entrypoint (built-in only for now)", m.Name)
}
