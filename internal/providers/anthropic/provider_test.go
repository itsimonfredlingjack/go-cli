package anthropic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenApiKeyIsMissingItShouldReturnAuthErrorOnStream(t *testing.T) {
	provider := NewProvider(Options{APIKey: ""})

	_, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenRequestHasNoMessagesItShouldReturnPermanentErrorOnStream(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key"})

	_, err := provider.Stream(context.Background(), providers.Request{})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenAnthropicStreamsTextItShouldEmitTextChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"content\":[]}}\n\n")
		io.WriteString(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hello\"}}\n\n")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"!\"}}\n\n")
		io.WriteString(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n")
		io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	text := collectStreamText(stream)
	if text != "Hello!" {
		t.Fatalf("expected Hello!, got %q", text)
	}
}

func TestWhenAnthropicReturnsErrorEventItShouldEmitError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		io.WriteString(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"Overloaded\"}}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("expected no error from Stream(), got %v", err)
	}

	events := collectStreamEvents(stream)
	if len(events) == 0 {
		t.Fatalf("expected at least one event")
	}
	last := events[len(events)-1]
	if last.Kind != providers.EventError {
		t.Fatalf("expected EventError, got %s", last.Kind)
	}
	if !strings.Contains(last.Text, "Overloaded") {
		t.Fatalf("expected Overloaded in error, got %q", last.Text)
	}
}

func TestWhenAnthropicReturns401ItShouldReturnAuthError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"error": map[string]string{"message": "Invalid API key"},
		})
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "bad-key", BaseURL: server.URL})

	_, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent (auth) retry class, got %v", err)
	}
}

func TestWhenContextIsCancelledItShouldCloseStreamPromptly(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		<-block
	}))
	defer server.Close()
	defer close(block)

	provider := NewProvider(Options{APIKey: "test-key", BaseURL: server.URL})

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := provider.Stream(ctx, providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	cancel()

	select {
	case _, ok := <-stream:
		if ok {
			t.Fatalf("expected stream to close after context cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("expected stream close after cancellation")
	}
}

func TestWhenCompleteReceivesTextChunksItShouldAggregateResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_1\",\"content\":[]}}\n\n")
		io.WriteString(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hel\"}}\n\n")
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n")
		io.WriteString(w, "event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n")
		io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "test-key", BaseURL: server.URL})

	resp, err := provider.Complete(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if resp.Content != "hello" {
		t.Fatalf("expected aggregated content hello, got %q", resp.Content)
	}
}

func collectStreamText(stream <-chan providers.StreamEvent) string {
	var b strings.Builder
	for e := range stream {
		if e.Kind == providers.EventTextChunk {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func collectStreamEvents(stream <-chan providers.StreamEvent) []providers.StreamEvent {
	out := make([]providers.StreamEvent, 0)
	for e := range stream {
		out = append(out, e)
	}
	return out
}
