package anthropic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
	mockprovider "github.com/codegentic/codegentic/internal/providers/mock"
)

const defaultDelay = 80 * time.Millisecond

// Options controls Anthropic adapter initialization.
type Options struct {
	APIKey  string
	BaseURL string
	Delay   time.Duration
}

// Provider is an Anthropic adapter scaffold that normalizes provider contracts.
type Provider struct {
	apiKey   string
	baseURL  string
	delegate providers.Provider
}

// NewProvider creates an Anthropic adapter provider.
func NewProvider(opts Options) *Provider {
	delay := opts.Delay
	if delay <= 0 {
		delay = defaultDelay
	}

	return &Provider{
		apiKey:   strings.TrimSpace(opts.APIKey),
		baseURL:  strings.TrimSpace(opts.BaseURL),
		delegate: mockprovider.NewProvider(delay),
	}
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return "anthropic"
}

// Complete aggregates streaming chunks into one response.
func (p *Provider) Complete(ctx context.Context, req providers.Request) (providers.Response, error) {
	stream, err := p.Stream(ctx, req)
	if err != nil {
		return providers.Response{}, err
	}

	var out strings.Builder
	for event := range stream {
		switch event.Kind {
		case providers.EventTextChunk:
			out.WriteString(event.Text)
		case providers.EventError:
			return providers.Response{}, errors.New(event.Text)
		}
	}

	return providers.Response{Content: out.String()}, nil
}

// Stream maps input into Anthropic-compatible payload shape and delegates behavior.
func (p *Provider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return nil, providers.MarkPermanent(fmt.Errorf("%w: missing Anthropic API key", providers.ErrAuth))
	}

	if _, err := buildMessagesRequest(req); err != nil {
		return nil, providers.MarkPermanent(err)
	}

	stream, err := p.delegate.Stream(ctx, req)
	if err != nil {
		return nil, err
	}
	return providers.EnforceStreamContract(ctx, stream), nil
}

type messagesRequest struct {
	Model    string             `json:"model"`
	System   string             `json:"system,omitempty"`
	Messages []anthropicMessage `json:"messages"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func buildMessagesRequest(req providers.Request) (messagesRequest, error) {
	messages := make([]anthropicMessage, 0, len(req.Messages))
	for _, message := range req.Messages {
		messages = append(messages, anthropicMessage{Role: message.Role, Content: message.Content})
	}
	if len(messages) == 0 {
		return messagesRequest{}, fmt.Errorf("anthropic request requires at least one message")
	}

	return messagesRequest{
		Model:    "claude-3-5-sonnet-latest",
		System:   strings.TrimSpace(req.SystemPrompt),
		Messages: messages,
	}, nil
}
