package di

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/codegentic/codegentic/internal/config"
	"github.com/codegentic/codegentic/internal/providers"
	anthropicprovider "github.com/codegentic/codegentic/internal/providers/anthropic"
	mockprovider "github.com/codegentic/codegentic/internal/providers/mock"
	openaiprovider "github.com/codegentic/codegentic/internal/providers/openai"
)

// DefaultProviderFactory resolves and creates a provider from config.
type DefaultProviderFactory struct {
	Env       EnvLookup
	MockDelay time.Duration
}

func (f DefaultProviderFactory) NewProvider(cfg config.Config) (providers.Provider, error) {
	envLookup := f.Env
	if envLookup == nil {
		envLookup = osEnvLookup{}
	}

	providerName := strings.ToLower(strings.TrimSpace(cfg.ProviderName))
	if providerName == "" {
		providerName = config.ProviderMock
	}

	switch providerName {
	case config.ProviderMock:
		delay := f.MockDelay
		if delay <= 0 {
			delay = 80 * time.Millisecond
		}
		return mockprovider.NewProvider(delay), nil

	case config.ProviderOpenAI:
		apiKey, err := providerAPIKey(envLookup, cfg)
		if err != nil {
			if isLocalhostOpenAIBase(cfg.ProviderBaseURL) {
				apiKey = "ollama"
			} else {
				return nil, err
			}
		}
		return openaiprovider.NewProvider(openaiprovider.Options{
			APIKey:  apiKey,
			BaseURL: cfg.ProviderBaseURL,
			Model:   strings.TrimSpace(cfg.ModelName),
		}), nil

	case config.ProviderAnthropic:
		apiKey, err := providerAPIKey(envLookup, cfg)
		if err != nil {
			return nil, err
		}
		return anthropicprovider.NewProvider(anthropicprovider.Options{
			APIKey:  apiKey,
			BaseURL: cfg.ProviderBaseURL,
			Model:   strings.TrimSpace(cfg.ModelName),
		}), nil
	default:
		return nil, providers.MarkPermanent(fmt.Errorf("unknown provider %q", providerName))
	}
}

func isLocalhostOpenAIBase(baseURL string) bool {
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func providerAPIKey(env EnvLookup, cfg config.Config) (string, error) {
	envKey := strings.TrimSpace(cfg.ProviderAPIKeyEnv)
	if envKey == "" {
		envKey = config.DefaultProviderAPIKeyEnv(cfg.ProviderName)
	}
	if strings.TrimSpace(envKey) == "" {
		return "", providers.MarkPermanent(fmt.Errorf("%w: no API key env configured", providers.ErrAuth))
	}

	value, ok := env.LookupEnv(envKey)
	if !ok || strings.TrimSpace(value) == "" {
		return "", providers.MarkPermanent(fmt.Errorf("%w: missing %s", providers.ErrAuth, envKey))
	}
	return strings.TrimSpace(value), nil
}
