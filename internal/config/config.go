package config

import (
	"time"

	"github.com/codegentic/codegentic/internal/tools/skills"
)

const (
	ProviderMock      = "mock"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

// Config is the root application configuration.
type Config struct {
	AppName     string
	ModelName   string
	SessionName string

	ProviderName      string
	ProviderBaseURL   string
	ProviderAPIKeyEnv string

	ProviderTimeout    time.Duration
	ToolTimeout        time.Duration
	ProviderMaxRetries int
	ToolMaxRetries     int
	RetryBackoff       time.Duration

	// SkillDirs are directories to scan for skill manifests (repo + user).
	SkillDirs []string
}

// DefaultConfig returns defaults used when no files are present.
func DefaultConfig() Config {
	return Config{
		AppName:            "Codegentic",
		ModelName:          "placeholder-model",
		SessionName:        "default-session",
		ProviderName:       ProviderMock,
		ProviderBaseURL:    "",
		ProviderAPIKeyEnv:  "",
		ProviderTimeout:    20 * time.Second,
		ToolTimeout:        10 * time.Second,
		ProviderMaxRetries: 2,
		ToolMaxRetries:     2,
		RetryBackoff:       200 * time.Millisecond,
		SkillDirs:          skills.DefaultSkillDirs(),
	}
}

// DefaultProviderAPIKeyEnv returns the default API key env var for a provider.
func DefaultProviderAPIKeyEnv(providerName string) string {
	switch providerName {
	case ProviderOpenAI:
		return "OPENAI_API_KEY"
	case ProviderAnthropic:
		return "ANTHROPIC_API_KEY"
	default:
		return ""
	}
}
