package openai

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestWhenDataLineHasSpaceItShouldParseValue(t *testing.T) {
	value, err := parseDataLine("data: hello")
	if err != nil {
		t.Fatalf("parse data line: %v", err)
	}
	if value != "hello" {
		t.Fatalf("expected hello, got %q", value)
	}
}

func TestWhenDataLineHasNoSpaceItShouldParseValue(t *testing.T) {
	value, err := parseDataLine("data:hello")
	if err != nil {
		t.Fatalf("parse data line: %v", err)
	}
	if value != "hello" {
		t.Fatalf("expected hello, got %q", value)
	}
}

func TestWhenStreamHasMultipleEventsItShouldParseAllDataPayloads(t *testing.T) {
	raw := strings.Join([]string{
		": heartbeat",
		"data: first",
		"",
		"data:second",
		"",
		"data: [DONE]",
		"",
	}, "\n")

	got := make([]string, 0, 4)
	err := parseSSEStream(context.Background(), strings.NewReader(raw), func(payload string) error {
		got = append(got, payload)
		return nil
	})
	if err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 events, got %d", len(got))
	}
	if got[0] != "first" || got[1] != "second" || got[2] != "[DONE]" {
		t.Fatalf("unexpected payload sequence: %+v", got)
	}
}

func TestWhenStreamEndsWithoutFinalBlankLineItShouldReturnFinalPayloadThenEOF(t *testing.T) {
	parser := newSSEParser(strings.NewReader("data: chunk"))

	payload, err := parser.nextEventData(context.Background())
	if err != nil {
		t.Fatalf("next event data: %v", err)
	}
	if payload != "chunk" {
		t.Fatalf("expected chunk payload, got %q", payload)
	}

	_, err = parser.nextEventData(context.Background())
	if err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestWhenContextIsCancelledItShouldReturnContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	parser := newSSEParser(strings.NewReader("data: chunk\n\n"))
	_, err := parser.nextEventData(ctx)
	if err == nil {
		t.Fatalf("expected context error")
	}
}
