package di

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/codegentic/codegentic/internal/cli/contracts"
	"github.com/codegentic/codegentic/internal/config"
)

// EnvLookup enables environment lookup injection for tests.
type EnvLookup interface {
	LookupEnv(key string) (string, bool)
}

type osEnvLookup struct{}

func (osEnvLookup) LookupEnv(key string) (string, bool) {
	return os.LookupEnv(key)
}

// DefaultConfigLoader applies file config, env overrides, then CLI overrides.
type DefaultConfigLoader struct {
	env EnvLookup
}

// NewDefaultConfigLoader creates a default config loader.
func NewDefaultConfigLoader(env EnvLookup) *DefaultConfigLoader {
	if env == nil {
		env = osEnvLookup{}
	}
	return &DefaultConfigLoader{env: env}
}

func (l *DefaultConfigLoader) Load(input contracts.GlobalInput) (config.Config, error) {
	input = input.Normalize()

	extraConfigPaths := make([]string, 0, 2)
	if path, ok := l.env.LookupEnv("CODEGENTIC_CONFIG"); ok && strings.TrimSpace(path) != "" {
		extraConfigPaths = append(extraConfigPaths, strings.TrimSpace(path))
	}
	if input.ConfigPath != "" {
		extraConfigPaths = append(extraConfigPaths, input.ConfigPath)
	}

	cfg, err := config.LoadWithOptions(config.LoadOptions{ExtraConfigPaths: extraConfigPaths})
	if err != nil {
		return config.Config{}, err
	}

	if err := l.applyEnvironmentOverrides(&cfg); err != nil {
		return config.Config{}, err
	}

	if input.AppName != "" {
		cfg.AppName = input.AppName
	}
	if input.ModelName != "" {
		cfg.ModelName = input.ModelName
	}
	if input.Session != "" {
		cfg.SessionName = input.Session
	}
	if input.ProviderName != "" {
		cfg.ProviderName = input.ProviderName
	}
	if input.ProviderBaseURL != "" {
		cfg.ProviderBaseURL = input.ProviderBaseURL
	}
	if input.ProviderAPIKeyEnv != "" {
		cfg.ProviderAPIKeyEnv = input.ProviderAPIKeyEnv
	}

	// normalize provider defaults after overrides
	cfg.ProviderName = strings.ToLower(strings.TrimSpace(cfg.ProviderName))
	cfg.ProviderBaseURL = strings.TrimSpace(cfg.ProviderBaseURL)
	cfg.ProviderAPIKeyEnv = strings.TrimSpace(cfg.ProviderAPIKeyEnv)
	if cfg.ProviderName == "" {
		cfg.ProviderName = config.ProviderMock
	}
	if cfg.ProviderAPIKeyEnv == "" {
		cfg.ProviderAPIKeyEnv = config.DefaultProviderAPIKeyEnv(cfg.ProviderName)
	}

	if err := config.Validate(cfg); err != nil {
		return config.Config{}, err
	}

	return cfg, nil
}

func (l *DefaultConfigLoader) Sources(input contracts.GlobalInput) []string {
	input = input.Normalize()
	sources := make([]string, 0, 6)
	sources = append(sources, "defaults")

	if userPath, err := config.UserConfigPath(); err == nil {
		sources = append(sources, sourceState(userPath))
	}
	sources = append(sources, sourceState(filepath.Join(".", "codegentic.toml")))

	if path, ok := l.env.LookupEnv("CODEGENTIC_CONFIG"); ok && strings.TrimSpace(path) != "" {
		sources = append(sources, sourceState(strings.TrimSpace(path)))
	}
	if input.ConfigPath != "" {
		sources = append(sources, sourceState(input.ConfigPath))
	}

	envApplied := l.activeEnvironmentOverrides()
	if len(envApplied) > 0 {
		sources = append(sources, fmt.Sprintf("environment overrides (applied: %s)", strings.Join(envApplied, ", ")))
	} else {
		sources = append(sources, "environment overrides (none)")
	}

	return sources
}

// APIKeyStatus reports whether provider API key material is available without exposing values.
func (l *DefaultConfigLoader) APIKeyStatus(cfg config.Config) string {
	if cfg.ProviderName == config.ProviderMock {
		return "not-required"
	}

	envKey := strings.TrimSpace(cfg.ProviderAPIKeyEnv)
	if envKey == "" {
		return "missing-env-key"
	}
	value, ok := l.env.LookupEnv(envKey)
	if !ok || strings.TrimSpace(value) == "" {
		return "missing"
	}
	return "set"
}

func sourceState(path string) string {
	if _, err := os.Stat(path); err == nil {
		return fmt.Sprintf("%s (applied)", path)
	}
	return fmt.Sprintf("%s (missing)", path)
}

func (l *DefaultConfigLoader) activeEnvironmentOverrides() []string {
	keys := []string{
		"CODEGENTIC_APP_NAME",
		"CODEGENTIC_MODEL_NAME",
		"CODEGENTIC_SESSION_NAME",
		"CODEGENTIC_PROVIDER",
		"CODEGENTIC_PROVIDER_BASE_URL",
		"CODEGENTIC_PROVIDER_API_KEY_ENV",
		"CODEGENTIC_PROVIDER_TIMEOUT",
		"CODEGENTIC_TOOL_TIMEOUT",
		"CODEGENTIC_PROVIDER_MAX_RETRIES",
		"CODEGENTIC_TOOL_MAX_RETRIES",
		"CODEGENTIC_RETRY_BACKOFF",
	}

	applied := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := l.env.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
			applied = append(applied, key)
		}
	}
	return applied
}

func (l *DefaultConfigLoader) applyEnvironmentOverrides(cfg *config.Config) error {
	if value, ok := l.env.LookupEnv("CODEGENTIC_APP_NAME"); ok && strings.TrimSpace(value) != "" {
		cfg.AppName = strings.TrimSpace(value)
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_MODEL_NAME"); ok && strings.TrimSpace(value) != "" {
		cfg.ModelName = strings.TrimSpace(value)
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_SESSION_NAME"); ok && strings.TrimSpace(value) != "" {
		cfg.SessionName = strings.TrimSpace(value)
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_PROVIDER"); ok && strings.TrimSpace(value) != "" {
		cfg.ProviderName = strings.ToLower(strings.TrimSpace(value))
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_PROVIDER_BASE_URL"); ok && strings.TrimSpace(value) != "" {
		cfg.ProviderBaseURL = strings.TrimSpace(value)
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_PROVIDER_API_KEY_ENV"); ok && strings.TrimSpace(value) != "" {
		cfg.ProviderAPIKeyEnv = strings.TrimSpace(value)
	}

	if value, ok := l.env.LookupEnv("CODEGENTIC_PROVIDER_TIMEOUT"); ok && strings.TrimSpace(value) != "" {
		duration, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("parse CODEGENTIC_PROVIDER_TIMEOUT: %w", err)
		}
		cfg.ProviderTimeout = duration
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_TOOL_TIMEOUT"); ok && strings.TrimSpace(value) != "" {
		duration, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("parse CODEGENTIC_TOOL_TIMEOUT: %w", err)
		}
		cfg.ToolTimeout = duration
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_RETRY_BACKOFF"); ok && strings.TrimSpace(value) != "" {
		duration, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("parse CODEGENTIC_RETRY_BACKOFF: %w", err)
		}
		cfg.RetryBackoff = duration
	}

	if value, ok := l.env.LookupEnv("CODEGENTIC_PROVIDER_MAX_RETRIES"); ok && strings.TrimSpace(value) != "" {
		retries, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("parse CODEGENTIC_PROVIDER_MAX_RETRIES: %w", err)
		}
		cfg.ProviderMaxRetries = retries
	}
	if value, ok := l.env.LookupEnv("CODEGENTIC_TOOL_MAX_RETRIES"); ok && strings.TrimSpace(value) != "" {
		retries, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("parse CODEGENTIC_TOOL_MAX_RETRIES: %w", err)
		}
		cfg.ToolMaxRetries = retries
	}

	return nil
}
