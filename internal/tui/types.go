package tui

import (
	"github.com/codegentic/codegentic/internal/agent"
	"github.com/codegentic/codegentic/internal/tui/components"
)

// MessageKind aliases component message kinds for the app model API.
type MessageKind = components.MessageKind

const (
	MessageUser      = components.MessageUser
	MessageAssistant = components.MessageAssistant
	MessageToolCall  = components.MessageToolCall
	MessageSystem    = components.MessageSystem
)

// Message aliases the component message entity.
type Message = components.Message

// AgentState captures the current high-level runtime state shown in the header.
type AgentState string

const (
	AgentStateIdle             AgentState = "idle"
	AgentStateThinking         AgentState = "thinking"
	AgentStateToolRunning      AgentState = "tool-running"
	AgentStateAwaitingApproval AgentState = "awaiting-approval"
	AgentStateError            AgentState = "error"
)

// Options controls initial model placeholders.
type Options struct {
	AppName      string
	ModelName    string
	SessionName  string
	ProviderName string
	SkillCount   int // number of loaded skills (0 = off)
	Loop         agent.Loop
	AutoApprove  bool
	RandomSeed   int64
	SnapshotMode bool // when true, use static icons (no spinner) for deterministic output
	InitialUI    UIState
}

// UIState captures persisted TUI UI preferences.
type UIState struct {
	SidebarFocus      int
	SidebarCollapsed  map[string]bool
	WorkspaceExpanded bool
}
