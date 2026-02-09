package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
	mockprovider "github.com/codegentic/codegentic/internal/providers/mock"
	"github.com/codegentic/codegentic/internal/tools"
)

type echoTool struct{}

func (echoTool) Name() string { return "echo_tool" }
func (echoTool) Description() string {
	return "echoes input"
}
func (echoTool) Run(_ context.Context, input string) (string, error) {
	return "tool-result: " + input, nil
}

type alwaysToolProvider struct{}

func (alwaysToolProvider) Name() string { return "always-tool" }
func (alwaysToolProvider) Complete(_ context.Context, _ providers.Request) (providers.Response, error) {
	return providers.Response{}, nil
}
func (alwaysToolProvider) Stream(_ context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
	out := make(chan providers.StreamEvent, 2)
	out <- providers.StreamEvent{
		Kind:      providers.EventToolCallStart,
		ToolName:  "echo_tool",
		ToolInput: "loop",
	}
	out <- providers.StreamEvent{Kind: providers.EventDone}
	close(out)
	return out, nil
}

type flakyStartProvider struct {
	mu       sync.Mutex
	failures int
	attempts int
	delegate providers.Provider
}

func (p *flakyStartProvider) Name() string { return "flaky-start" }

func (p *flakyStartProvider) Complete(_ context.Context, _ providers.Request) (providers.Response, error) {
	return providers.Response{}, nil
}

func (p *flakyStartProvider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	p.mu.Lock()
	p.attempts++
	attempt := p.attempts
	p.mu.Unlock()

	if attempt <= p.failures {
		return nil, providers.MarkTransient(errors.New("temporary provider start failure"))
	}

	return p.delegate.Stream(ctx, req)
}

type timeoutProvider struct{}

func (timeoutProvider) Name() string { return "timeout-provider" }

func (timeoutProvider) Complete(_ context.Context, _ providers.Request) (providers.Response, error) {
	return providers.Response{}, nil
}

func (timeoutProvider) Stream(ctx context.Context, _ providers.Request) (<-chan providers.StreamEvent, error) {
	out := make(chan providers.StreamEvent)
	go func() {
		defer close(out)
		<-ctx.Done()
	}()
	return out, nil
}

type flakyTool struct {
	mu    sync.Mutex
	calls int
}

func (f *flakyTool) Name() string { return "echo_tool" }

func (f *flakyTool) Description() string { return "flaky tool" }

func (f *flakyTool) Run(_ context.Context, input string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls == 1 {
		return "", tools.MarkUnavailable(errors.New("temporary tool failure"))
	}
	return "tool-result: " + input, nil
}

type invalidTool struct {
	mu    sync.Mutex
	calls int
}

func (t *invalidTool) Name() string { return "echo_tool" }

func (t *invalidTool) Description() string { return "invalid input tool" }

func (t *invalidTool) Run(_ context.Context, _ string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.calls++
	return "", tools.MarkInvalidInput(errors.New("invalid payload"))
}

func TestWhenProviderStreamsNormallyItShouldEmitThinkingTextAndDone(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system")
	stream, err := loop.RunTurn(context.Background(), "hello")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}

	events := collectLoopEvents(stream)
	if !hasLoopKind(events, EventThinking) {
		t.Fatalf("expected thinking event")
	}
	if !hasLoopKind(events, EventTextChunk) {
		t.Fatalf("expected text chunk event")
	}
	if events[len(events)-1].Kind != EventDone {
		t.Fatalf("expected done as final event, got %s", events[len(events)-1].Kind)
	}
}

func TestWhenProviderRequestsToolItShouldExecuteToolAndEmitToolLifecycleEvents(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system")
	stream, err := loop.RunTurn(context.Background(), "please run tool")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)

	if !hasLoopKind(events, EventToolCallStart) {
		t.Fatalf("expected tool call start event")
	}
	if !hasLoopKind(events, EventToolCallDone) {
		t.Fatalf("expected tool call done event")
	}
	if !hasLoopKind(events, EventTextChunk) {
		t.Fatalf("expected text chunk after tool completion")
	}

	startID := firstToolCallID(events, EventToolCallStart)
	doneID := firstToolCallID(events, EventToolCallDone)
	if startID == "" || doneID == "" {
		t.Fatalf("expected non-empty tool call IDs")
	}
	if startID != doneID {
		t.Fatalf("expected start/done tool call IDs to match, got %q and %q", startID, doneID)
	}
}

func TestWhenToolIterationsExceedLimitItShouldEmitErrorAndDone(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(alwaysToolProvider{}, registry, "system")
	stream, err := loop.RunTurn(context.Background(), "tool forever")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)

	last := events[len(events)-1]
	if last.Kind != EventDone {
		t.Fatalf("expected done as final event, got %s", last.Kind)
	}
	if !hasLoopKind(events, EventError) {
		t.Fatalf("expected error event")
	}
	if !hasLoopErrorContaining(events, "max tool iterations") {
		t.Fatalf("expected max tool iterations error")
	}
}

func TestWhenProviderStartFailsTransientlyItShouldRetryAndSucceed(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	provider := &flakyStartProvider{
		failures: 1,
		delegate: mockprovider.NewProvider(1 * time.Millisecond),
	}
	loop := NewLoop(provider, registry, "system", WithPolicy(LoopPolicy{
		ProviderTimeout:    2 * time.Second,
		ToolTimeout:        1 * time.Second,
		ProviderMaxRetries: 2,
		ToolMaxRetries:     1,
		RetryBackoff:       1 * time.Millisecond,
		MaxToolIterations:  10,
	}))

	stream, err := loop.RunTurn(context.Background(), "hello")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)
	if !hasLoopKind(events, EventTextChunk) {
		t.Fatalf("expected text chunk after retry")
	}
	if provider.attempts < 2 {
		t.Fatalf("expected at least two provider stream attempts, got %d", provider.attempts)
	}
}

func TestWhenProviderTimesOutItShouldEmitErrorAndDone(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(timeoutProvider{}, registry, "system", WithPolicy(LoopPolicy{
		ProviderTimeout:    20 * time.Millisecond,
		ToolTimeout:        20 * time.Millisecond,
		ProviderMaxRetries: 1,
		ToolMaxRetries:     0,
		RetryBackoff:       1 * time.Millisecond,
		MaxToolIterations:  10,
	}))

	stream, err := loop.RunTurn(context.Background(), "hello")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)
	if !hasLoopErrorContaining(events, "provider timeout") {
		t.Fatalf("expected provider timeout error, got %+v", events)
	}
	if events[len(events)-1].Kind != EventDone {
		t.Fatalf("expected done as final event, got %s", events[len(events)-1].Kind)
	}
}

func TestWhenToolFailsTransientlyItShouldRetryAndComplete(t *testing.T) {
	registry := tools.NewRegistry()
	tool := &flakyTool{}
	if err := registry.Register(tool); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system", WithPolicy(LoopPolicy{
		ProviderTimeout:    1 * time.Second,
		ToolTimeout:        1 * time.Second,
		ProviderMaxRetries: 1,
		ToolMaxRetries:     2,
		RetryBackoff:       1 * time.Millisecond,
		MaxToolIterations:  10,
	}))
	stream, err := loop.RunTurn(context.Background(), "please run tool")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)

	if tool.calls != 2 {
		t.Fatalf("expected transient tool retry to run twice, got %d", tool.calls)
	}
	if !hasLoopKind(events, EventToolCallDone) {
		t.Fatalf("expected tool done event")
	}
	if !hasLoopKind(events, EventTextChunk) {
		t.Fatalf("expected assistant text chunk event")
	}
}

func TestWhenToolFailsWithInvalidInputItShouldNotRetry(t *testing.T) {
	registry := tools.NewRegistry()
	tool := &invalidTool{}
	if err := registry.Register(tool); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system", WithPolicy(LoopPolicy{
		ProviderTimeout:    1 * time.Second,
		ToolTimeout:        1 * time.Second,
		ProviderMaxRetries: 0,
		ToolMaxRetries:     3,
		RetryBackoff:       1 * time.Millisecond,
		MaxToolIterations:  10,
	}))
	stream, err := loop.RunTurn(context.Background(), "please run tool")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}
	events := collectLoopEvents(stream)

	if tool.calls != 1 {
		t.Fatalf("expected no retries for invalid input, got %d calls", tool.calls)
	}
	if !hasLoopKind(events, EventError) {
		t.Fatalf("expected loop error event")
	}
}

func TestWhenContextIsCancelledItShouldStopStreamingAndCloseChannel(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(echoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := NewLoop(mockprovider.NewProvider(30*time.Millisecond), registry, "system")
	ctx, cancel := context.WithCancel(context.Background())
	stream, err := loop.RunTurn(ctx, "hello")
	if err != nil {
		t.Fatalf("run turn: %v", err)
	}

	time.AfterFunc(40*time.Millisecond, cancel)

	done := make(chan struct{})
	go func() {
		for range stream {
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(800 * time.Millisecond):
		t.Fatal("expected loop stream to close after cancellation")
	}
}

func collectLoopEvents(stream <-chan Event) []Event {
	events := make([]Event, 0, 16)
	for event := range stream {
		events = append(events, event)
	}
	if len(events) == 0 {
		panic(fmt.Sprintf("expected at least one event, got %d", len(events)))
	}
	return events
}

func hasLoopKind(events []Event, kind EventKind) bool {
	for _, event := range events {
		if event.Kind == kind {
			return true
		}
	}
	return false
}

func hasLoopErrorContaining(events []Event, needle string) bool {
	for _, event := range events {
		if event.Kind == EventError && strings.Contains(event.Content, needle) {
			return true
		}
	}
	return false
}

func firstToolCallID(events []Event, kind EventKind) string {
	for _, event := range events {
		if event.Kind == kind {
			return event.ToolCallID
		}
	}
	return ""
}
