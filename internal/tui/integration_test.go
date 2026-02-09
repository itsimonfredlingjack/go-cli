package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/codegentic/codegentic/internal/agent"
	mockprovider "github.com/codegentic/codegentic/internal/providers/mock"
	"github.com/codegentic/codegentic/internal/tools"
)

type integrationEchoTool struct{}

func (integrationEchoTool) Name() string { return "echo_tool" }

func (integrationEchoTool) Description() string { return "integration echo" }

func (integrationEchoTool) Run(_ context.Context, input string) (string, error) {
	return "tool-result: " + input, nil
}

func TestWhenRuntimeLoopStreamsIntoModelItShouldRenderToolLifecycleAndAssistantReply(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(integrationEchoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := agent.NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system")
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})

	for _, r := range "please run tool" {
		model.Update(tea.KeyPressMsg(tea.Key{Text: string(r), Code: r}))
	}
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	for cmd != nil {
		msg := cmd()
		_, cmd = model.Update(msg)
	}

	if model.streaming {
		t.Fatalf("expected streaming to be false after stream completion")
	}
	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle state after completion, got %s", model.agentState)
	}

	hasToolMessage := false
	hasAssistantMessage := false
	for _, message := range model.messages {
		if message.Kind == MessageToolCall && strings.Contains(message.Content, "echo_tool") {
			hasToolMessage = true
		}
		if message.Kind == MessageAssistant && strings.Contains(message.Content, "Tool echo_tool output") {
			hasAssistantMessage = true
		}
	}

	if !hasToolMessage {
		t.Fatalf("expected tool lifecycle message in model output")
	}
	if !hasAssistantMessage {
		t.Fatalf("expected assistant message derived from tool output")
	}
}

func TestWhenEscapeCancelsActiveRuntimeLoopItShouldKeepModelStable(t *testing.T) {
	registry := tools.NewRegistry()
	if err := registry.Register(integrationEchoTool{}); err != nil {
		t.Fatalf("register tool: %v", err)
	}

	loop := agent.NewLoop(mockprovider.NewProvider(40*time.Millisecond), registry, "system")
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})

	for _, r := range "hello" {
		model.Update(tea.KeyPressMsg(tea.Key{Text: string(r), Code: r}))
	}
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))

	if model.streaming {
		t.Fatalf("expected streaming to be false after cancel")
	}
	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle state after cancel, got %s", model.agentState)
	}

	last := model.messages[len(model.messages)-1]
	if last.Kind != MessageSystem || last.Content != "Request cancelled by user" {
		t.Fatalf("expected cancellation message, got %s %q", last.Kind, last.Content)
	}
}
