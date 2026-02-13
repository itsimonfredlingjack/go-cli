package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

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

func TestWhenWriteFileRunsAgentStatusShowsPatchSmithDeterministically(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0o644)

	registry := tools.NewRegistry()
	_ = registry.Register(tools.NewReadFileTool(dir))
	_ = registry.Register(tools.NewWriteFileTool(dir))

	loop := agent.NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system")
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})

	for _, r := range "write a file" {
		model.Update(tea.KeyPressMsg(tea.Key{Text: string(r), Code: r}))
	}
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	for cmd != nil {
		msg := cmd()
		_, cmd = model.Update(msg)
	}

	if model.streaming {
		t.Fatalf("expected streaming to be false")
	}
	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle, got %s", model.agentState)
	}

	if model.agentStatus == nil {
		t.Fatalf("expected agentStatus to be set")
	}
	if model.agentStatus[agent.RolePatchSmith] != agent.AgentStateDone {
		t.Fatalf("expected PatchSmith done, got %s", model.agentStatus[agent.RolePatchSmith])
	}

	sidebar := model.renderSidebar(40, 30)
	plain := strings.ToLower(ansi.Strip(sidebar))
	if !strings.Contains(plain, "patchsmith") {
		t.Fatalf("expected sidebar to contain PatchSmith")
	}
	// Must show completion: either "done" or last action (write_file / test.txt)
	hasDone := strings.Contains(plain, "done")
	hasLastAction := strings.Contains(plain, "write_file") || strings.Contains(plain, "test.txt")
	if !hasDone && !hasLastAction {
		t.Fatalf("expected sidebar to show done status or last action, got %q", plain)
	}
}

func TestWhenEditFileRunsSidebarShowsTasksAndChangesDeterministically(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main() {}"), 0o644)

	registry := tools.NewRegistry()
	_ = registry.Register(tools.NewReadFileTool(dir))
	_ = registry.Register(tools.NewEditFileTool(dir))

	loop := agent.NewLoop(mockprovider.NewProvider(1*time.Millisecond), registry, "system")
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})

	for _, r := range "edit main" {
		model.Update(tea.KeyPressMsg(tea.Key{Text: string(r), Code: r}))
	}
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	for cmd != nil {
		msg := cmd()
		_, cmd = model.Update(msg)
	}

	plain := strings.ToLower(ansi.Strip(model.renderSidebar(40, 35)))
	if !strings.Contains(plain, "tasks") {
		t.Fatalf("expected TASKS section, got %q", plain)
	}
	if !strings.Contains(plain, "changes") {
		t.Fatalf("expected CHANGES section, got %q", plain)
	}
	if !strings.Contains(plain, "main.go") {
		t.Fatalf("expected main.go in changes, got %q", plain)
	}
}

func TestWhenApprovalPendingPreviewRendersWithTruncation(t *testing.T) {
	longContent := strings.Repeat("line of content here\n", 50)
	input := fmt.Sprintf(`{"path":"big.txt","content":%q}`, longContent)
	preview := buildApprovalPreview("write_file", input)

	model := NewModel(Options{RandomSeed: 1})
	model.width = 80
	model.pendingApproval = &pendingApprovalState{
		toolName: "write_file",
		input:    input,
		role:     agent.RolePatchSmith,
		preview:  preview,
	}

	panel := model.renderReviewApprovePanel(76)
	plain := ansi.Strip(panel)
	if !strings.Contains(plain, "REVIEW") {
		t.Fatalf("expected REVIEW & APPROVE header")
	}
	if !strings.Contains(plain, "big.txt") {
		t.Fatalf("expected path in preview")
	}
	// Long content should be truncated (bytes in summary, or truncation marker)
	if !strings.Contains(plain, "bytes") && !strings.Contains(plain, "truncated") && !strings.Contains(plain, "more") {
		t.Fatalf("expected bytes summary or truncation marker")
	}
}

func TestWhenApprovalPendingShowsReviewPanelAndBlockedIndicators(t *testing.T) {
	preview := buildApprovalPreview("write_file", `{"path":"x.txt","content":"hello"}`)
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 120
	model.height = 28
	model.pendingApproval = &pendingApprovalState{
		toolName: "write_file",
		input:    `{"path":"x.txt"}`,
		role:     agent.RolePatchSmith,
		preview:  preview,
	}
	model.workItems = []workItem{{Seq: 1, Role: agent.RolePatchSmith, ToolName: "write_file", Status: "blocked", ArgsHint: "x.txt"}}
	model.agentStatus = map[agent.AgentRole]agent.AgentState{agent.RolePatchSmith: agent.AgentStateWaitingApproval}

	panel := model.renderReviewApprovePanel(116)
	plainPanel := ansi.Strip(panel)
	if !strings.Contains(plainPanel, "REVIEW") {
		t.Fatalf("expected REVIEW & APPROVE panel, got %q", plainPanel)
	}

	sidebar := model.renderSidebar(34, 24)
	plainSidebar := ansi.Strip(sidebar)
	if !strings.Contains(plainSidebar, "blocked") && !strings.Contains(plainSidebar, "\u23f8") {
		t.Fatalf("expected blocked icon or label in TASKS, got %q", plainSidebar)
	}
	if !strings.Contains(plainSidebar, "PatchSmith") {
		t.Fatalf("expected PatchSmith in AGENTS, got %q", plainSidebar)
	}
}
