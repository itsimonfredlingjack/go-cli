package openai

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

func TestWhenNameIsRequestedItShouldReturnOpenAI(t *testing.T) {
	provider := NewProvider(Options{APIKey: "token"})
	if provider.Name() != "openai" {
		t.Fatalf("expected provider name openai, got %q", provider.Name())
	}
}

func TestWhenCompleteIsCalledItShouldAggregateChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"he\"},\"finish_reason\":null}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"llo\"},\"finish_reason\":\"stop\"}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	response, err := provider.Complete(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if strings.TrimSpace(response.Content) != "hello" {
		t.Fatalf("expected aggregated response hello, got %q", response.Content)
	}
}

func TestWhenOpenAIStreamsTextItShouldEmitTextChunksAndDone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hel\"},\"finish_reason\":null}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"lo\"},\"finish_reason\":\"stop\"}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	if !hasKind(events, providers.EventTextChunk) {
		t.Fatalf("expected text chunks")
	}
	if events[len(events)-1].Kind != providers.EventDone {
		t.Fatalf("expected done event, got %s", events[len(events)-1].Kind)
	}
}

func TestWhenToolCallArgumentsAreSplitAcrossChunksItShouldEmitSingleCompleteToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"read_file\",\"arguments\":\"{\\\"path\\\":\"}}]},\"finish_reason\":null}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"main.go\\\"\"}}]},\"finish_reason\":null}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "tool"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	toolEvents := eventsByKind(events, providers.EventToolCallStart)
	if len(toolEvents) != 1 {
		t.Fatalf("expected one tool call start, got %d", len(toolEvents))
	}
	if toolEvents[0].ToolName != "read_file" {
		t.Fatalf("expected tool read_file, got %q", toolEvents[0].ToolName)
	}
	if toolEvents[0].ToolInput != `{"path":"main.go"}` {
		t.Fatalf("expected complete tool args, got %q", toolEvents[0].ToolInput)
	}
}

func TestWhenResponseContainsMultipleToolCallsItShouldEmitAllToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"tool_a\",\"arguments\":\"{}\"}},{\"index\":1,\"function\":{\"name\":\"tool_b\",\"arguments\":\"{}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "tool"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	toolEvents := eventsByKind(events, providers.EventToolCallStart)
	if len(toolEvents) != 2 {
		t.Fatalf("expected two tool events, got %d", len(toolEvents))
	}
}

func TestWhenToolResultsAreProvidedItShouldSendAssistantAndToolMessagesInRequest(t *testing.T) {
	var captured chatCompletionsRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL, Model: "gpt-test"})
	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
		Tools:    []providers.ToolDefinition{{Name: "read_file", Description: "Read file"}},
		ToolResults: []providers.ToolResult{{
			Name:   "read_file",
			Input:  `{"path":"main.go"}`,
			Output: "done",
		}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	_ = collectEvents(stream)

	if captured.Model != "gpt-test" {
		t.Fatalf("expected model gpt-test, got %q", captured.Model)
	}
	if len(captured.Tools) != 1 {
		t.Fatalf("expected one tool definition, got %d", len(captured.Tools))
	}

	hasAssistantToolCalls := false
	hasToolRole := false
	for _, message := range captured.Messages {
		if message.Role == "assistant" && len(message.ToolCalls) > 0 {
			hasAssistantToolCalls = true
		}
		if message.Role == "tool" && message.ToolCallID != "" {
			hasToolRole = true
		}
	}
	if !hasAssistantToolCalls || !hasToolRole {
		t.Fatalf("expected assistant/tool message pair in outbound payload")
	}
}

func TestWhenHTTPErrorIsReturnedItShouldClassifyRetryClassAndExposeMessage(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		retryAfter string
		wantClass  providers.RetryClass
	}{
		{name: "auth", statusCode: http.StatusUnauthorized, wantClass: providers.RetryClassPermanent},
		{name: "rate_limited", statusCode: http.StatusTooManyRequests, retryAfter: "5", wantClass: providers.RetryClassTransient},
		{name: "internal", statusCode: http.StatusInternalServerError, wantClass: providers.RetryClassTransient},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if testCase.retryAfter != "" {
					w.Header().Set("Retry-After", testCase.retryAfter)
				}
				w.WriteHeader(testCase.statusCode)
				_, _ = io.WriteString(w, `{"error":{"message":"bad request"}}`)
			}))
			defer server.Close()

			provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
			_, err := provider.Stream(context.Background(), providers.Request{Messages: []providers.Message{{Role: "user", Content: "x"}}})
			if err == nil {
				t.Fatalf("expected error")
			}
			if providers.ClassifyError(err) != testCase.wantClass {
				t.Fatalf("expected class %s, got %s", testCase.wantClass, providers.ClassifyError(err))
			}
			if !strings.Contains(err.Error(), "OpenAI API error") {
				t.Fatalf("expected user-facing OpenAI message, got %v", err)
			}
		})
	}
}

func TestWhenAdditionalHTTPErrorStatusesAreReturnedItShouldMapRetryClass(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantClass  providers.RetryClass
	}{
		{name: "not_found", statusCode: http.StatusNotFound, wantClass: providers.RetryClassPermanent},
		{name: "bad_gateway", statusCode: http.StatusBadGateway, wantClass: providers.RetryClassTransient},
		{name: "gateway_timeout", statusCode: http.StatusGatewayTimeout, wantClass: providers.RetryClassTransient},
		{name: "teapot", statusCode: http.StatusTeapot, wantClass: providers.RetryClassPermanent},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(testCase.statusCode)
				_, _ = io.WriteString(w, `{"error":{"message":"status failure"}}`)
			}))
			defer server.Close()

			provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
			_, err := provider.Stream(context.Background(), providers.Request{Messages: []providers.Message{{Role: "user", Content: "x"}}})
			if err == nil {
				t.Fatalf("expected error")
			}
			if providers.ClassifyError(err) != testCase.wantClass {
				t.Fatalf("expected class %s, got %s", testCase.wantClass, providers.ClassifyError(err))
			}
		})
	}
}

func TestWhenStreamDisconnectsMidResponseItShouldEmitErrorEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"},\"finish_reason\":null}]}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	if !hasKind(events, providers.EventError) {
		t.Fatalf("expected error event on mid-stream disconnect")
	}
}

func TestWhenSSEPayloadJSONIsBrokenItShouldEmitErrorEvent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {broken json}\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(context.Background(), providers.Request{Messages: []providers.Message{{Role: "user", Content: "hello"}}})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	if !hasKind(events, providers.EventError) {
		t.Fatalf("expected stream error event")
	}
}

func TestWhenContextIsCancelledItShouldStopStreamPromptly(t *testing.T) {
	blocked := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		<-blocked
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL})
	stream, err := provider.Stream(ctx, providers.Request{Messages: []providers.Message{{Role: "user", Content: "hello"}}})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	done := make(chan struct{})
	go func() {
		for range stream {
		}
		close(done)
	}()

	cancel()
	close(blocked)

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected stream to close quickly")
	}
}

func TestWhenBaseURLHasTrailingSlashItShouldStillUseChatCompletionsPath(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL + "/"})
	stream, err := provider.Stream(context.Background(), providers.Request{Messages: []providers.Message{{Role: "user", Content: "hello"}}})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	_ = collectEvents(stream)
	if !called {
		t.Fatalf("expected server to be called")
	}
}

func TestWhenModelIsConfiguredItShouldAppearInOutgoingRequest(t *testing.T) {
	var captured chatCompletionsRequest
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

	provider := NewProvider(Options{APIKey: "token", BaseURL: server.URL, Model: "gpt-4.1"})
	stream, err := provider.Stream(context.Background(), providers.Request{Messages: []providers.Message{{Role: "user", Content: "hello"}}})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	_ = collectEvents(stream)

	if captured.Model != "gpt-4.1" {
		t.Fatalf("expected model gpt-4.1, got %q", captured.Model)
	}
}

func TestWhenBaseURLIsInvalidItShouldReturnPermanentError(t *testing.T) {
	provider := NewProvider(Options{APIKey: "token", BaseURL: "://bad-url"})
	_, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent error class")
	}
}

func TestWhenReadErrorMessageGetsPlainTextItShouldReturnTrimmedContent(t *testing.T) {
	message := readErrorMessage(strings.NewReader("  plain error  "))
	if message != "plain error" {
		t.Fatalf("expected trimmed plain error, got %q", message)
	}
}

func TestWhenParseRetryAfterIsInvalidItShouldReturnFalse(t *testing.T) {
	if _, ok := parseRetryAfterSeconds("abc"); ok {
		t.Fatalf("expected parse failure")
	}
	if value, ok := parseRetryAfterSeconds("7"); !ok || value != 7 {
		t.Fatalf("expected parsed value 7")
	}
}

func collectEvents(stream <-chan providers.StreamEvent) []providers.StreamEvent {
	events := make([]providers.StreamEvent, 0, 16)
	for event := range stream {
		events = append(events, event)
	}
	return events
}

func hasKind(events []providers.StreamEvent, kind providers.StreamEventKind) bool {
	for _, event := range events {
		if event.Kind == kind {
			return true
		}
	}
	return false
}

func eventsByKind(events []providers.StreamEvent, kind providers.StreamEventKind) []providers.StreamEvent {
	out := make([]providers.StreamEvent, 0, len(events))
	for _, event := range events {
		if event.Kind == kind {
			out = append(out, event)
		}
	}
	return out
}
