package di

import (
	"github.com/codegentic/codegentic/internal/config"
	"github.com/codegentic/codegentic/internal/tools"
	"github.com/codegentic/codegentic/internal/tools/skills"
)

// DefaultToolRegistryFactory registers built-in tools and loads skills from directories.
type DefaultToolRegistryFactory struct{}

func (DefaultToolRegistryFactory) NewRegistry(cfg config.Config) (*tools.Registry, error) {
	registry := tools.NewRegistry()
	if err := registry.Register(tools.EchoTool{}); err != nil {
		return nil, err
	}
	if err := registry.Register(tools.NewReadFileTool("")); err != nil {
		return nil, err
	}
	if err := registry.Register(tools.NewWriteFileTool("")); err != nil {
		return nil, err
	}
	if err := registry.Register(tools.NewEditFileTool("")); err != nil {
		return nil, err
	}
	if err := registry.Register(tools.NewListDirTool("")); err != nil {
		return nil, err
	}
	if err := registry.Register(tools.NewGrepTool("")); err != nil {
		return nil, err
	}
	skillDirs := cfg.SkillDirs
	if len(skillDirs) == 0 {
		skillDirs = skills.DefaultSkillDirs()
	}
	loader := skills.NewLoader(skillDirs)
	loaded, err := loader.Load()
	if err != nil {
		return nil, err
	}
	for _, s := range loaded {
		tool, err := skills.ManifestToTool(s.Manifest, s.BaseDir)
		if err != nil {
			continue
		}
		_ = registry.Register(tool)
	}
	return registry, nil
}
