package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWhenNoConfigFilesExistItShouldReturnDefaults(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	defaults := DefaultConfig()
	if !reflect.DeepEqual(cfg, defaults) {
		t.Fatalf("expected defaults %+v, got %+v", defaults, cfg)
	}
}

func TestWhenUserAndLocalConfigsExistItShouldApplyHierarchicalOverrides(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	userConfigDir := filepath.Join(tempDir, ".codegentic")
	if err := os.MkdirAll(userConfigDir, 0o755); err != nil {
		t.Fatalf("mkdir user config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userConfigDir, "config.toml"), []byte(`app_name = "UserApp"
model_name = "user-model"
provider_timeout = "30s"
`), 0o600); err != nil {
		t.Fatalf("write user config: %v", err)
	}

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`model_name = "local-model"
session_name = "local-session"
provider_max_retries = 1
retry_backoff = "500ms"
`), 0o600); err != nil {
		t.Fatalf("write local config: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if cfg.AppName != "UserApp" {
		t.Fatalf("expected app_name from user config, got %q", cfg.AppName)
	}
	if cfg.ModelName != "local-model" {
		t.Fatalf("expected model_name from local config, got %q", cfg.ModelName)
	}
	if cfg.SessionName != "local-session" {
		t.Fatalf("expected session_name from local config, got %q", cfg.SessionName)
	}
	if cfg.ProviderTimeout != 30*time.Second {
		t.Fatalf("expected provider_timeout override, got %s", cfg.ProviderTimeout)
	}
	if cfg.ProviderMaxRetries != 1 {
		t.Fatalf("expected provider_max_retries override, got %d", cfg.ProviderMaxRetries)
	}
	if cfg.RetryBackoff != 500*time.Millisecond {
		t.Fatalf("expected retry_backoff override, got %s", cfg.RetryBackoff)
	}
}

func TestWhenConfigHasUnknownKeyItShouldReturnParseError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`unknown_key = "value"`), 0o600); err != nil {
		t.Fatalf("write malformed config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	_, err = Load()
	if err == nil {
		t.Fatalf("expected parse error from unknown key")
	}
	if !strings.Contains(err.Error(), "unknown keys") {
		t.Fatalf("expected unknown key parse error, got %v", err)
	}
}

func TestWhenConfigValueTypeIsInvalidItShouldReturnParseError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`app_name = 1`), 0o600); err != nil {
		t.Fatalf("write malformed config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	if _, err := Load(); err == nil {
		t.Fatalf("expected parse error from invalid value type")
	}
}

func TestWhenExtraConfigPathIsMissingItShouldReturnError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	_, err := LoadWithOptions(LoadOptions{ExtraConfigPaths: []string{filepath.Join(tempDir, "missing.toml")}})
	if err == nil {
		t.Fatalf("expected error when required extra config path is missing")
	}
	if !strings.Contains(err.Error(), "missing.toml") {
		t.Fatalf("expected missing path in error, got %v", err)
	}
}

func TestWhenConfigValidationFailsItShouldReturnValidationError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`provider_max_retries = -1`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	_, err = Load()
	if err == nil {
		t.Fatalf("expected validation error")
	}
	if !strings.Contains(err.Error(), "provider_max_retries") {
		t.Fatalf("expected provider_max_retries validation error, got %v", err)
	}
}

func TestWhenProviderNameIsUnknownItShouldReturnValidationError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`provider_name = "unknown"`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	_, err = Load()
	if err == nil {
		t.Fatalf("expected validation error")
	}
	if !strings.Contains(err.Error(), "provider_name") {
		t.Fatalf("expected provider_name validation error, got %v", err)
	}
}

func TestWhenProviderRequiresApiKeyEnvItShouldPopulateDefaultEnvKey(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	if err := os.WriteFile(filepath.Join(tempDir, "codegentic.toml"), []byte(`provider_name = "openai"`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(oldWD)
	})
	if err := os.Chdir(tempDir); err != nil {
		t.Fatalf("chdir temp dir: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.ProviderAPIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("expected default provider api key env OPENAI_API_KEY, got %q", cfg.ProviderAPIKeyEnv)
	}
}

func TestWhenUserStatePathIsRequestedItShouldPointToHomeCodegenticFile(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("HOME", tempDir)

	path, err := UserStatePath()
	if err != nil {
		t.Fatalf("user state path: %v", err)
	}

	expected := filepath.Join(tempDir, ".codegentic", "ui_state.json")
	if path != expected {
		t.Fatalf("expected %q, got %q", expected, path)
	}
}
