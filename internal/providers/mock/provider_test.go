package mock

import (
	"context"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenPromptIsNormalItShouldStreamThinkingTextChunksAndDone(t *testing.T) {
	provider := NewProvider(1 * time.Millisecond)

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{
			{Role: "user", Content: "hello"},
		},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	events := collectEvents(stream)
	if len(events) < 3 {
		t.Fatalf("expected at least 3 events, got %d", len(events))
	}

	if events[0].Kind != providers.EventThinking {
		t.Fatalf("expected first event to be thinking, got %s", events[0].Kind)
	}
	if events[len(events)-1].Kind != providers.EventDone {
		t.Fatalf("expected last event to be done, got %s", events[len(events)-1].Kind)
	}

	textChunks := 0
	for _, event := range events {
		if event.Kind == providers.EventTextChunk {
			textChunks++
		}
	}
	if textChunks == 0 {
		t.Fatalf("expected text chunks in stream")
	}
}

func TestWhenPromptContainsToolItShouldEmitToolRequestThenToolDoneOnFollowUp(t *testing.T) {
	provider := NewProvider(1 * time.Millisecond)

	first, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{
			{Role: "user", Content: "please use tool"},
		},
	})
	if err != nil {
		t.Fatalf("first stream: %v", err)
	}
	firstEvents := collectEvents(first)

	if !hasKind(firstEvents, providers.EventToolCallStart) {
		t.Fatalf("expected tool call start event")
	}
	if firstEvents[len(firstEvents)-1].Kind != providers.EventDone {
		t.Fatalf("expected done event at the end of first stream")
	}

	second, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{
			{Role: "user", Content: "please use tool"},
		},
		ToolResults: []providers.ToolResult{
			{Name: "echo_tool", Input: "please use tool", Output: "ok"},
		},
	})
	if err != nil {
		t.Fatalf("second stream: %v", err)
	}
	secondEvents := collectEvents(second)
	if !hasKind(secondEvents, providers.EventToolCallDone) {
		t.Fatalf("expected tool call done event on follow-up stream")
	}
	if !hasKind(secondEvents, providers.EventTextChunk) {
		t.Fatalf("expected text chunk event on follow-up stream")
	}
}

func TestWhenPromptContainsErrorItShouldEmitErrorAndDone(t *testing.T) {
	provider := NewProvider(1 * time.Millisecond)

	stream, err := provider.Stream(context.Background(), providers.Request{
		Messages: []providers.Message{
			{Role: "user", Content: "show error"},
		},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	events := collectEvents(stream)

	if !hasKind(events, providers.EventError) {
		t.Fatalf("expected error event")
	}
	if hasKind(events, providers.EventDone) {
		t.Fatalf("expected no done event after terminal error")
	}
}

func TestWhenContextIsCancelledItShouldStopStreamingQuickly(t *testing.T) {
	provider := NewProvider(20 * time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stream, err := provider.Stream(ctx, providers.Request{
		Messages: []providers.Message{
			{Role: "user", Content: "hello"},
		},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}

	done := make(chan struct{})
	count := 0
	go func() {
		for range stream {
			count++
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("expected stream to close quickly after cancellation")
	}

	if count != 0 {
		t.Fatalf("expected zero events after pre-cancelled context, got %d", count)
	}
}

func collectEvents(stream <-chan providers.StreamEvent) []providers.StreamEvent {
	events := make([]providers.StreamEvent, 0, 8)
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
