package di

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/config"
	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenProviderIsMockItShouldCreateMockProviderWithoutApiKey(t *testing.T) {
	factory := DefaultProviderFactory{Env: stubEnv{}, MockDelay: 1 * time.Millisecond}

	provider, err := factory.NewProvider(config.Config{ProviderName: config.ProviderMock})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if provider.Name() != "mock-echo" {
		t.Fatalf("expected mock provider, got %q", provider.Name())
	}
}

func TestWhenProviderNeedsApiKeyAndIsMissingItShouldReturnAuthError(t *testing.T) {
	factory := DefaultProviderFactory{Env: stubEnv{}, MockDelay: 1 * time.Millisecond}

	_, err := factory.NewProvider(config.Config{
		ProviderName:      config.ProviderOpenAI,
		ProviderAPIKeyEnv: "OPENAI_API_KEY",
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("expected missing env key in error, got %v", err)
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenOpenAIBaseURLIsLocalhostAndApiKeyIsMissingItShouldUsePlaceholder(t *testing.T) {
	var authHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	factory := DefaultProviderFactory{Env: stubEnv{}}
	provider, err := factory.NewProvider(config.Config{
		ProviderName:      config.ProviderOpenAI,
		ProviderBaseURL:   server.URL,
		ProviderAPIKeyEnv: "OPENAI_API_KEY",
		ModelName:         "llama3",
	})
	if err != nil {
		t.Fatalf("expected success for localhost without key, got %v", err)
	}

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	for range stream {
	}

	if authHeader == "" {
		t.Fatalf("expected placeholder auth header for Ollama compatibility")
	}
}

func TestWhenProviderIsUnknownItShouldReturnPermanentError(t *testing.T) {
	factory := DefaultProviderFactory{Env: stubEnv{}}

	_, err := factory.NewProvider(config.Config{ProviderName: "unknown"})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenOpenAIProviderIsCreatedItShouldUseConfiguredModelInRequest(t *testing.T) {
	type outgoingRequest struct {
		Model string `json:"model"`
	}

	var captured outgoingRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	factory := DefaultProviderFactory{Env: stubEnv{"OPENAI_API_KEY": "token"}}
	provider, err := factory.NewProvider(config.Config{
		ProviderName:      config.ProviderOpenAI,
		ProviderBaseURL:   server.URL,
		ProviderAPIKeyEnv: "OPENAI_API_KEY",
		ModelName:         "gpt-4.1-mini",
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	for range stream {
	}

	if captured.Model != "gpt-4.1-mini" {
		t.Fatalf("expected model gpt-4.1-mini, got %q", captured.Model)
	}
}
