package di

import (
	"context"
	"io"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/codegentic/codegentic/internal/agent"
	"github.com/codegentic/codegentic/internal/cli/contracts"
	"github.com/codegentic/codegentic/internal/config"
	"github.com/codegentic/codegentic/internal/providers"
	"github.com/codegentic/codegentic/internal/tools"
)

// VersionInfo holds build-time metadata.
type VersionInfo struct {
	Version string
	Commit  string
	Date    string
}

// ConfigLoader resolves configuration from files/env/CLI overrides.
type ConfigLoader interface {
	Load(input contracts.GlobalInput) (config.Config, error)
	Sources(input contracts.GlobalInput) []string
	APIKeyStatus(cfg config.Config) string
}

// ToolRegistryFactory creates a configured tool registry.
type ToolRegistryFactory interface {
	NewRegistry(cfg config.Config) (*tools.Registry, error)
}

// ProviderFactory creates model providers from config.
type ProviderFactory interface {
	NewProvider(cfg config.Config) (providers.Provider, error)
}

// LoopFactory creates agent loops.
type LoopFactory interface {
	NewLoop(cfg config.Config, registry *tools.Registry, opts ...agent.LoopOption) (agent.Loop, error)
}

// ProgramRunner runs the interactive TUI program.
type ProgramRunner interface {
	Run(model tea.Model) error
}

// Container is the dependency graph root for CLI command handlers.
type Container struct {
	Logger              *slog.Logger
	ConfigLoader        ConfigLoader
	ToolRegistryFactory ToolRegistryFactory
	LoopFactory         LoopFactory
	ProgramRunner       ProgramRunner
	VersionInfo         VersionInfo
}

// BootstrapOptions controls container assembly.
type BootstrapOptions struct {
	Logger              *slog.Logger
	ConfigLoader        ConfigLoader
	ToolRegistryFactory ToolRegistryFactory
	ProviderFactory     ProviderFactory
	LoopFactory         LoopFactory
	ProgramRunner       ProgramRunner
	Env                 EnvLookup
	VersionInfo         VersionInfo
	SystemPrompt        string
	ProviderDelay       time.Duration
	LogOutput           io.Writer
}

// NewContainer assembles all dependencies with production-safe defaults.
func NewContainer(opts BootstrapOptions) (*Container, error) {
	logger := opts.Logger
	if logger == nil {
		logWriter := opts.LogOutput
		if logWriter == nil {
			logWriter = io.Discard
		}
		logger = slog.New(slog.NewTextHandler(logWriter, nil))
	}

	configLoader := opts.ConfigLoader
	if configLoader == nil {
		configLoader = NewDefaultConfigLoader(opts.Env)
	}

	toolRegistryFactory := opts.ToolRegistryFactory
	if toolRegistryFactory == nil {
		toolRegistryFactory = DefaultToolRegistryFactory{}
	}

	providerFactory := opts.ProviderFactory
	if providerFactory == nil {
		delay := opts.ProviderDelay
		if delay <= 0 {
			delay = 80 * time.Millisecond
		}
		providerFactory = DefaultProviderFactory{Env: opts.Env, MockDelay: delay}
	}

	loopFactory := opts.LoopFactory
	if loopFactory == nil {
		systemPrompt := opts.SystemPrompt
		if systemPrompt == "" {
			systemPrompt = "You are Codegentic, a pragmatic coding assistant."
		}
		loopFactory = DefaultLoopFactory{
			ProviderFactory: providerFactory,
			SystemPrompt:    systemPrompt,
		}
	}

	programRunner := opts.ProgramRunner
	if programRunner == nil {
		programRunner = BubbleProgramRunner{}
	}

	return &Container{
		Logger:              logger,
		ConfigLoader:        configLoader,
		ToolRegistryFactory: toolRegistryFactory,
		LoopFactory:         loopFactory,
		ProgramRunner:       programRunner,
		VersionInfo:         opts.VersionInfo,
	}, nil
}

// BubbleProgramRunner is the default Bubble Tea runner.
type BubbleProgramRunner struct{}

func (BubbleProgramRunner) Run(model tea.Model) error {
	_, err := tea.NewProgram(model).Run()
	return err
}

// DefaultLoopFactory builds RuntimeLoop instances from config and registry.
type DefaultLoopFactory struct {
	ProviderFactory ProviderFactory
	SystemPrompt    string
}

func (f DefaultLoopFactory) NewLoop(cfg config.Config, registry *tools.Registry, opts ...agent.LoopOption) (agent.Loop, error) {
	provider, err := f.ProviderFactory.NewProvider(cfg)
	if err != nil {
		return nil, err
	}

	policy := agent.LoopPolicy{
		ProviderTimeout:    cfg.ProviderTimeout,
		ToolTimeout:        cfg.ToolTimeout,
		ProviderMaxRetries: cfg.ProviderMaxRetries,
		ToolMaxRetries:     cfg.ToolMaxRetries,
		RetryBackoff:       cfg.RetryBackoff,
	}

	allOpts := append([]agent.LoopOption{agent.WithPolicy(policy)}, opts...)
	return agent.NewLoop(provider, registry, f.SystemPrompt, allOpts...), nil
}

// RunPrompt streams a single turn and aggregates assistant output.
func RunPrompt(ctx context.Context, loop agent.Loop, prompt string) (string, error) {
	stream, err := loop.RunTurn(ctx, prompt)
	if err != nil {
		return "", err
	}

	out := ""
	for event := range stream {
		switch event.Kind {
		case agent.EventTextChunk:
			out += event.Content
		case agent.EventError:
			return out, errPrompt{message: event.Content}
		}
	}
	return out, nil
}

type errPrompt struct {
	message string
}

func (e errPrompt) Error() string {
	return e.message
}
