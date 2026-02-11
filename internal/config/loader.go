package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type partialConfig struct {
	AppName     *string `toml:"app_name"`
	ModelName   *string `toml:"model_name"`
	SessionName *string `toml:"session_name"`

	ProviderName      *string `toml:"provider_name"`
	ProviderBaseURL   *string `toml:"provider_base_url"`
	ProviderAPIKeyEnv *string `toml:"provider_api_key_env"`

	ProviderTimeout    *time.Duration `toml:"provider_timeout"`
	ToolTimeout        *time.Duration `toml:"tool_timeout"`
	ProviderMaxRetries *int           `toml:"provider_max_retries"`
	ToolMaxRetries     *int           `toml:"tool_max_retries"`
	RetryBackoff       *time.Duration `toml:"retry_backoff"`
}

// LoadOptions controls optional config loading behavior.
type LoadOptions struct {
	// ExtraConfigPaths are loaded after default paths and are required when set.
	ExtraConfigPaths []string
}

// Load reads defaults, then user config, then local config.
func Load() (Config, error) {
	return LoadWithOptions(LoadOptions{})
}

// LoadWithOptions reads and merges config files with the same precedence as Load,
// then applies any additional override files.
func LoadWithOptions(opts LoadOptions) (Config, error) {
	cfg := DefaultConfig()

	defaultPaths, err := defaultConfigPaths()
	if err != nil {
		return Config{}, err
	}

	for _, path := range defaultPaths {
		p, err := parseFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return Config{}, err
		}
		applyPartial(&cfg, p)
	}

	for _, path := range opts.ExtraConfigPaths {
		p, err := parseFile(path)
		if err != nil {
			return Config{}, err
		}
		applyPartial(&cfg, p)
	}

	normalizeConfig(&cfg)
	if err := Validate(cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func defaultConfigPaths() ([]string, error) {
	userPath, err := UserConfigPath()
	if err != nil {
		return nil, err
	}

	return []string{
		userPath,
		filepath.Join(".", "codegentic.toml"),
	}, nil
}

// UserConfigPath returns the default per-user config path.
func UserConfigPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(homeDir, ".codegentic", "config.toml"), nil
}

// UserStatePath returns the default per-user persisted UI state path.
func UserStatePath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(homeDir, ".codegentic", "ui_state.json"), nil
}

func parseFile(path string) (partialConfig, error) {
	var out partialConfig

	meta, err := toml.DecodeFile(path, &out)
	if err != nil {
		return partialConfig{}, fmt.Errorf("parse %s: %w", path, err)
	}

	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		unknown := make([]string, 0, len(undecoded))
		for _, key := range undecoded {
			unknown = append(unknown, key.String())
		}
		sort.Strings(unknown)
		return partialConfig{}, fmt.Errorf("parse %s: unknown keys: %s", path, strings.Join(unknown, ", "))
	}

	return out, nil
}

func applyPartial(cfg *Config, p partialConfig) {
	if p.AppName != nil {
		cfg.AppName = *p.AppName
	}
	if p.ModelName != nil {
		cfg.ModelName = *p.ModelName
	}
	if p.SessionName != nil {
		cfg.SessionName = *p.SessionName
	}
	if p.ProviderName != nil {
		cfg.ProviderName = *p.ProviderName
	}
	if p.ProviderBaseURL != nil {
		cfg.ProviderBaseURL = *p.ProviderBaseURL
	}
	if p.ProviderAPIKeyEnv != nil {
		cfg.ProviderAPIKeyEnv = *p.ProviderAPIKeyEnv
	}
	if p.ProviderTimeout != nil {
		cfg.ProviderTimeout = *p.ProviderTimeout
	}
	if p.ToolTimeout != nil {
		cfg.ToolTimeout = *p.ToolTimeout
	}
	if p.ProviderMaxRetries != nil {
		cfg.ProviderMaxRetries = *p.ProviderMaxRetries
	}
	if p.ToolMaxRetries != nil {
		cfg.ToolMaxRetries = *p.ToolMaxRetries
	}
	if p.RetryBackoff != nil {
		cfg.RetryBackoff = *p.RetryBackoff
	}
}

func normalizeConfig(cfg *Config) {
	cfg.AppName = strings.TrimSpace(cfg.AppName)
	cfg.ModelName = strings.TrimSpace(cfg.ModelName)
	cfg.SessionName = strings.TrimSpace(cfg.SessionName)
	cfg.ProviderName = strings.ToLower(strings.TrimSpace(cfg.ProviderName))
	cfg.ProviderBaseURL = strings.TrimSpace(cfg.ProviderBaseURL)
	cfg.ProviderAPIKeyEnv = strings.TrimSpace(cfg.ProviderAPIKeyEnv)

	if cfg.ProviderName == "" {
		cfg.ProviderName = ProviderMock
	}
	if cfg.ProviderAPIKeyEnv == "" {
		cfg.ProviderAPIKeyEnv = DefaultProviderAPIKeyEnv(cfg.ProviderName)
	}
}

// Validate verifies that config values are internally consistent.
func Validate(cfg Config) error {
	if cfg.ProviderName == "" {
		return fmt.Errorf("provider_name must not be empty")
	}
	if cfg.ProviderName != ProviderMock && cfg.ProviderName != ProviderOpenAI && cfg.ProviderName != ProviderAnthropic {
		return fmt.Errorf("provider_name must be one of: %s, %s, %s", ProviderMock, ProviderOpenAI, ProviderAnthropic)
	}
	if cfg.ProviderBaseURL != "" {
		if _, err := url.ParseRequestURI(cfg.ProviderBaseURL); err != nil {
			return fmt.Errorf("provider_base_url must be a valid URL: %w", err)
		}
	}

	if cfg.ProviderTimeout <= 0 {
		return fmt.Errorf("provider_timeout must be greater than zero")
	}
	if cfg.ToolTimeout <= 0 {
		return fmt.Errorf("tool_timeout must be greater than zero")
	}
	if cfg.ProviderMaxRetries < 0 {
		return fmt.Errorf("provider_max_retries must be greater than or equal to zero")
	}
	if cfg.ToolMaxRetries < 0 {
		return fmt.Errorf("tool_max_retries must be greater than or equal to zero")
	}
	if cfg.RetryBackoff <= 0 {
		return fmt.Errorf("retry_backoff must be greater than zero")
	}

	if cfg.ProviderName != ProviderMock && strings.TrimSpace(cfg.ProviderAPIKeyEnv) == "" {
		return fmt.Errorf("provider_api_key_env must be set for provider %q", cfg.ProviderName)
	}

	return nil
}
