package contracts

import (
	"fmt"
	"strings"
	"time"
)

// GlobalInput captures validated root-level CLI inputs.
type GlobalInput struct {
	ConfigPath        string `json:"config,omitempty" validate:"omitempty,max=2048"`
	AppName           string `json:"app,omitempty" validate:"omitempty,max=128"`
	ModelName         string `json:"model,omitempty" validate:"omitempty,max=128"`
	Session           string `json:"session,omitempty" validate:"omitempty,max=128"`
	ProviderName      string `json:"provider,omitempty" validate:"omitempty,oneof=mock openai anthropic"`
	ProviderBaseURL   string `json:"provider_base_url,omitempty" validate:"omitempty,max=512"`
	ProviderAPIKeyEnv string `json:"provider_api_key_env,omitempty" validate:"omitempty,max=128"`
}

// Normalize trims whitespace on user-provided text values.
func (in GlobalInput) Normalize() GlobalInput {
	in.ConfigPath = strings.TrimSpace(in.ConfigPath)
	in.AppName = strings.TrimSpace(in.AppName)
	in.ModelName = strings.TrimSpace(in.ModelName)
	in.Session = strings.TrimSpace(in.Session)
	in.ProviderName = strings.ToLower(strings.TrimSpace(in.ProviderName))
	in.ProviderBaseURL = strings.TrimSpace(in.ProviderBaseURL)
	in.ProviderAPIKeyEnv = strings.TrimSpace(in.ProviderAPIKeyEnv)
	return in
}

// ChatInput captures validated input for the chat command.
type ChatInput struct {
	Prompt      string `json:"prompt,omitempty" validate:"omitempty,max=32768"`
	Timeout     string `json:"timeout,omitempty" validate:"omitempty,duration_gt_zero"`
	AutoApprove bool   `json:"auto_approve,omitempty"`
}

// Normalize trims whitespace on user-provided fields.
func (in ChatInput) Normalize() ChatInput {
	in.Prompt = SanitizeFreeformText(in.Prompt)
	in.Timeout = strings.TrimSpace(in.Timeout)
	return in
}

// SanitizeFreeformText trims outer whitespace and removes unsafe control runes.
// It preserves newlines, carriage returns, and tabs for normal prompt usage.
func SanitizeFreeformText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	var out strings.Builder
	out.Grow(len(value))
	for _, r := range value {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			out.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			continue
		default:
			out.WriteRune(r)
		}
	}

	return strings.TrimSpace(out.String())
}

// TimeoutDuration parses timeout override.
func (in ChatInput) TimeoutDuration() (time.Duration, bool, error) {
	if strings.TrimSpace(in.Timeout) == "" {
		return 0, false, nil
	}

	d, err := time.ParseDuration(in.Timeout)
	if err != nil {
		return 0, false, fmt.Errorf("timeout must be a valid duration: %w", err)
	}
	if d <= 0 {
		return 0, false, fmt.Errorf("timeout must be greater than zero")
	}

	return d, true, nil
}

// ConfigShowInput captures validated input for config show.
type ConfigShowInput struct{}

// VersionInput captures validated input for version.
type VersionInput struct{}
