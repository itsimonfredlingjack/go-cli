package di

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/cli/contracts"
	"github.com/codegentic/codegentic/internal/config"
)

type stubEnv map[string]string

func (e stubEnv) LookupEnv(key string) (string, bool) {
	value, ok := e[key]
	return value, ok
}

func TestWhenContainerIsBootstrappedItShouldProvideDefaultDependencies(t *testing.T) {
	container, err := NewContainer(BootstrapOptions{})
	if err != nil {
		t.Fatalf("new container: %v", err)
	}
	if container.ConfigLoader == nil {
		t.Fatalf("expected config loader")
	}
	if container.ToolRegistryFactory == nil {
		t.Fatalf("expected tool registry factory")
	}
	if container.LoopFactory == nil {
		t.Fatalf("expected loop factory")
	}
	if container.ProgramRunner == nil {
		t.Fatalf("expected program runner")
	}
}

func TestWhenConfigLoaderReceivesEnvOverridesItShouldApplyThem(t *testing.T) {
	loader := NewDefaultConfigLoader(stubEnv{
		"CODEGENTIC_APP_NAME":             "EnvApp",
		"CODEGENTIC_PROVIDER":             "openai",
		"CODEGENTIC_PROVIDER_API_KEY_ENV": "OPENAI_API_KEY",
		"CODEGENTIC_PROVIDER_TIMEOUT":     "7s",
		"CODEGENTIC_TOOL_MAX_RETRIES":     "5",
	})

	tempDir := t.TempDir()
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
	t.Setenv("HOME", tempDir)

	cfg, err := loader.Load(contracts.GlobalInput{})
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.AppName != "EnvApp" {
		t.Fatalf("expected env app override, got %q", cfg.AppName)
	}
	if cfg.ProviderTimeout != 7*time.Second {
		t.Fatalf("expected provider timeout 7s, got %s", cfg.ProviderTimeout)
	}
	if cfg.ToolMaxRetries != 5 {
		t.Fatalf("expected tool max retries 5, got %d", cfg.ToolMaxRetries)
	}
	if cfg.ProviderName != "openai" {
		t.Fatalf("expected provider openai, got %q", cfg.ProviderName)
	}
	if cfg.ProviderAPIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("expected api key env OPENAI_API_KEY, got %q", cfg.ProviderAPIKeyEnv)
	}
}

func TestWhenConfigLoaderHasBadEnvValueItShouldReturnValidationError(t *testing.T) {
	loader := NewDefaultConfigLoader(stubEnv{
		"CODEGENTIC_PROVIDER_TIMEOUT": "not-duration",
	})

	tempDir := t.TempDir()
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
	t.Setenv("HOME", tempDir)

	_, err = loader.Load(contracts.GlobalInput{})
	if err == nil {
		t.Fatalf("expected parse error")
	}
	if !strings.Contains(err.Error(), "CODEGENTIC_PROVIDER_TIMEOUT") {
		t.Fatalf("expected env key in error, got %v", err)
	}
}

func TestWhenProviderApiKeyIsMissingItShouldReportStatusMissing(t *testing.T) {
	loader := NewDefaultConfigLoader(stubEnv{})
	status := loader.APIKeyStatus(config.Config{
		ProviderName:      config.ProviderOpenAI,
		ProviderAPIKeyEnv: "OPENAI_API_KEY",
	})
	if status != "missing" {
		t.Fatalf("expected missing, got %q", status)
	}
}
