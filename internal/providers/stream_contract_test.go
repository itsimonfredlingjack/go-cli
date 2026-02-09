package providers

import (
	"context"
	"testing"
)

func TestWhenStreamEndsWithoutTerminalItShouldEmitDone(t *testing.T) {
	in := make(chan StreamEvent, 1)
	in <- StreamEvent{Kind: EventTextChunk, Text: "hello"}
	close(in)

	out := EnforceStreamContract(context.Background(), in)
	got := collectStreamEvents(out)

	if len(got) != 2 {
		t.Fatalf("expected 2 events, got %d", len(got))
	}
	if got[0].Kind != EventTextChunk {
		t.Fatalf("expected first event text chunk, got %s", got[0].Kind)
	}
	if got[1].Kind != EventDone {
		t.Fatalf("expected terminal done event, got %s", got[1].Kind)
	}
}

func TestWhenStreamEmitsErrorThenDoneItShouldForwardOnlyFirstTerminalEvent(t *testing.T) {
	in := make(chan StreamEvent, 2)
	in <- StreamEvent{Kind: EventError, Text: "boom"}
	in <- StreamEvent{Kind: EventDone}
	close(in)

	out := EnforceStreamContract(context.Background(), in)
	got := collectStreamEvents(out)

	if len(got) != 1 {
		t.Fatalf("expected 1 event, got %d", len(got))
	}
	if got[0].Kind != EventError {
		t.Fatalf("expected terminal error event, got %s", got[0].Kind)
	}
}

func TestWhenStreamIsNilItShouldEmitErrorEvent(t *testing.T) {
	out := EnforceStreamContract(context.Background(), nil)
	got := collectStreamEvents(out)

	if len(got) != 1 {
		t.Fatalf("expected 1 event, got %d", len(got))
	}
	if got[0].Kind != EventError {
		t.Fatalf("expected error event, got %s", got[0].Kind)
	}
}

func collectStreamEvents(stream <-chan StreamEvent) []StreamEvent {
	out := make([]StreamEvent, 0, 8)
	for event := range stream {
		out = append(out, event)
	}
	return out
}
