package anthropic

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenApiKeyIsMissingItShouldReturnAuthErrorOnStream(t *testing.T) {
	provider := NewProvider(Options{APIKey: "", Delay: 1 * time.Millisecond})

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
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})

	_, err := provider.Stream(context.Background(), providers.Request{})
	if err == nil {
		t.Fatalf("expected error")
	}
	if providers.ClassifyError(err) != providers.RetryClassPermanent {
		t.Fatalf("expected permanent retry class")
	}
}

func TestWhenBuildingMessagesRequestItShouldMapSystemAndMessages(t *testing.T) {
	req := providers.Request{
		SystemPrompt: "  system prompt  ",
		Messages: []providers.Message{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "world"},
		},
	}

	out, err := buildMessagesRequest(req)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if out.Model != "claude-3-5-sonnet-latest" {
		t.Fatalf("expected model claude-3-5-sonnet-latest, got %q", out.Model)
	}
	if out.System != "system prompt" {
		t.Fatalf("expected trimmed system prompt, got %q", out.System)
	}
	if len(out.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(out.Messages))
	}
	if out.Messages[0].Role != "user" || out.Messages[0].Content != "hello" {
		t.Fatalf("unexpected first message: %+v", out.Messages[0])
	}
	if out.Messages[1].Role != "assistant" || out.Messages[1].Content != "world" {
		t.Fatalf("unexpected second message: %+v", out.Messages[1])
	}
}

func TestWhenCompleteReceivesTextChunksItShouldAggregateResponse(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})
	provider.delegate = stubProvider{
		streamFn: func(_ context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
			out := make(chan providers.StreamEvent, 3)
			out <- providers.StreamEvent{Kind: providers.EventTextChunk, Text: "hel"}
			out <- providers.StreamEvent{Kind: providers.EventTextChunk, Text: "lo"}
			out <- providers.StreamEvent{Kind: providers.EventDone}
			close(out)
			return out, nil
		},
	}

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

func TestWhenCompleteReceivesErrorEventItShouldReturnError(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})
	provider.delegate = stubProvider{
		streamFn: func(_ context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
			out := make(chan providers.StreamEvent, 2)
			out <- providers.StreamEvent{Kind: providers.EventError, Text: "anthropic failed"}
			out <- providers.StreamEvent{Kind: providers.EventDone}
			close(out)
			return out, nil
		},
	}

	_, err := provider.Complete(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "anthropic failed") {
		t.Fatalf("expected surfaced stream error, got %v", err)
	}
}

func TestWhenDelegateClosesWithoutTerminalEventItShouldEmitDoneViaStreamContract(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})
	provider.delegate = stubProvider{
		streamFn: func(_ context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
			out := make(chan providers.StreamEvent, 1)
			out <- providers.StreamEvent{Kind: providers.EventThinking, Text: "thinking"}
			close(out)
			return out, nil
		},
	}

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	events := collectEvents(stream)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Kind != providers.EventThinking {
		t.Fatalf("expected first event thinking, got %s", events[0].Kind)
	}
	if events[1].Kind != providers.EventDone {
		t.Fatalf("expected terminal done event, got %s", events[1].Kind)
	}
}

func TestWhenDelegateReturnsErrorItShouldSurfaceErrorFromStream(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})
	provider.delegate = stubProvider{
		streamFn: func(_ context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
			return nil, providers.MarkUnavailable(errors.New("upstream unavailable"))
		},
	}

	_, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, providers.ErrUnavailable) {
		t.Fatalf("expected unavailable tag, got %v", err)
	}
}

func TestWhenContextIsCancelledItShouldCloseStreamPromptly(t *testing.T) {
	provider := NewProvider(Options{APIKey: "test-key", Delay: 1 * time.Millisecond})
	provider.delegate = stubProvider{
		streamFn: func(ctx context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
			out := make(chan providers.StreamEvent)
			go func() {
				defer close(out)
				<-ctx.Done()
			}()
			return out, nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := provider.Stream(ctx, providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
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
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("expected stream close after cancellation")
	}
}

type stubProvider struct {
	streamFn func(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error)
}

func (s stubProvider) Name() string {
	return "stub"
}

func (s stubProvider) Complete(ctx context.Context, req providers.Request) (providers.Response, error) {
	stream, err := s.Stream(ctx, req)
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

func (s stubProvider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	if s.streamFn == nil {
		return nil, errors.New("streamFn not configured")
	}
	return s.streamFn(ctx, req)
}

func collectEvents(stream <-chan providers.StreamEvent) []providers.StreamEvent {
	events := make([]providers.StreamEvent, 0)
	for event := range stream {
		events = append(events, event)
	}
	return events
}
