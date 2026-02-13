package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/codegentic/codegentic/internal/agent"
	"github.com/codegentic/codegentic/internal/cli/contracts"
	"github.com/codegentic/codegentic/internal/tools"
	"github.com/codegentic/codegentic/internal/tui/components"
	"github.com/codegentic/codegentic/internal/tui/styles"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
	scrollStep    = 3

	activityTickRate      = 125 * time.Millisecond
	thinkingMinTicks      = 16 // 2s at 8fps
	thinkingMaxTicks      = 24 // 3s at 8fps
	defaultToolActionText = "working"

	// PR2: workspace constraints
	MaxTasksShown          = 10
	ArgsHintMaxLen         = 60
	MaxChangedShown        = 20
	PathMaxLen             = 40
	PreviewMaxLines        = 12
	PreviewMaxCharsPerLine = 120
	PreviewMaxTotalChars   = 2000
)

type initMsg struct{}

type activityTickMsg struct {
	now time.Time
}

type streamEventMsg struct {
	streamID int
	event    agent.Event
}

type streamDoneMsg struct {
	streamID int
}

type toolRunState struct {
	MessageIndex int
	StartedAt    time.Time
	ToolName     string
	ToolCallID   string
	Input        string
	Action       string
}

// workItem is a task in the TASKS queue, built from events.
type workItem struct {
	Seq        int64
	Role       agent.AgentRole
	ToolName   string
	ArgsHint   string
	Status     string // "running" | "blocked" | "done" | "failed"
	ToolCallID string
	StartedAt  time.Time
}

// changedFile tracks files modified in the session (write_file/edit_file).
type changedFile struct {
	Path   string
	Change string // "created" | "modified" | "touched"
	Role   agent.AgentRole
}

// Model is the root bubbletea model for the Codegentic shell.
type Model struct {
	width      int
	height     int
	inputRunes []rune

	chatScroll int
	messages   []Message

	agentState  AgentState
	activeTool  string
	lastEvent   string
	totalTokens int

	streaming         bool
	streamID          int
	activeStreamID    int
	activeAssistantIx int
	streamEvents      <-chan agent.Event
	cancelStream      context.CancelFunc

	activeTools map[string]toolRunState

	// agentStatus tracks per-agent role status for multi-agent visibility.
	agentStatus map[agent.AgentRole]agent.AgentState
	// agentLastAction shows last tool + hint per role (AGENTS polish).
	agentLastAction map[agent.AgentRole]string

	// workItems is the TASKS queue (newest-first, max MaxTasksShown).
	workItems   []workItem
	workItemSeq int64

	// changedFiles is the CHANGES list (session-scoped, write/edit only).
	changedFiles []changedFile

	pulseFrame             int
	thinkingPhrase         string
	thinkingTicksUntilSwap int
	thinkingPhrases        []string
	rng                    *rand.Rand

	appName      string
	modelName    string
	sessionName  string
	providerName string
	skillCount   int
	autoApprove  bool

	sidebarFocus          int
	sidebarCollapsed      map[string]bool
	sidebarHoverSectionID string
	showShortcuts         bool

	loop            agent.Loop
	theme           styles.Theme
	messageRenderer components.MessageRenderer

	pendingApproval   *pendingApprovalState
	snapshotMode      bool // when true, use static icons for deterministic snapshots
	workspaceExpanded bool // when true, show full sidebar; when false, show mini-cards (Tab toggles)
}

type pendingApprovalState struct {
	toolName string
	input    string
	role     agent.AgentRole
	respChan chan tools.ApprovalResult
	preview  *approvalPreview
}

type approvalPreview struct {
	ToolName       string
	Path           string
	Summary        string
	ContentPreview string // first N lines for write_file
	OldSnippet     string // for edit_file
	NewSnippet     string // for edit_file
}

// NewModel constructs the root TUI model.
func NewModel(opts Options) *Model {
	theme := styles.NewTheme()

	appName := opts.AppName
	if appName == "" {
		appName = "Codegentic"
	}

	modelName := opts.ModelName
	if modelName == "" {
		modelName = "placeholder-model"
	}

	sessionName := opts.SessionName
	if sessionName == "" {
		sessionName = "default-session"
	}

	seed := opts.RandomSeed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}

	m := &Model{
		width:             defaultWidth,
		height:            defaultHeight,
		agentState:        AgentStateIdle,
		lastEvent:         "Ready",
		activeAssistantIx: -1,
		activeTools:       make(map[string]toolRunState),
		thinkingPhrases:   defaultThinkingPhrases(),
		rng:               rand.New(rand.NewSource(seed)),
		appName:           appName,
		modelName:         modelName,
		sessionName:       sessionName,
		providerName:      opts.ProviderName,
		skillCount:        opts.SkillCount,
		sidebarFocus:      0,
		sidebarCollapsed:  defaultSidebarCollapsedState(),
		agentStatus:       defaultAgentStatus(),
		agentLastAction:   make(map[agent.AgentRole]string),
		showShortcuts:     false,
		loop:              opts.Loop,
		autoApprove:       opts.AutoApprove,
		snapshotMode:      opts.SnapshotMode,
		theme:             theme,
		messageRenderer: components.NewMessageRenderer(theme, components.MessageRendererOptions{
			UserName:      "You",
			AssistantName: appName,
		}),
	}
	m.applyInitialUIState(opts.InitialUI)
	return m
}

// Init seeds the first system message.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		func() tea.Msg { return initMsg{} },
		activityTickCmd(),
	)
}

func activityTickCmd() tea.Cmd {
	return tea.Tick(activityTickRate, func(now time.Time) tea.Msg {
		return activityTickMsg{now: now}
	})
}

// Update handles keyboard/mouse/resize events.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case initMsg:
		m.appendMessage(MessageSystem, "Session started")
	case activityTickMsg:
		m.onActivityTick(typed.now)
		return m, activityTickCmd()
	case tea.WindowSizeMsg:
		m.width = max(1, typed.Width)
		m.height = max(4, typed.Height)
		m.clampScroll()
	case tea.KeyPressMsg:
		return m.handleKey(typed)
	case tea.MouseClickMsg:
		m.handleMouseClick(typed)
	case tea.MouseMotionMsg:
		m.handleMouseMotion(typed)
	case tea.MouseWheelMsg:
		mouse := typed.Mouse()
		switch mouse.Button {
		case tea.MouseWheelUp:
			m.scrollBy(-scrollStep)
		case tea.MouseWheelDown:
			m.scrollBy(scrollStep)
		}
	case streamEventMsg:
		if typed.streamID != m.activeStreamID {
			return m, nil
		}
		if typed.event.Kind == agent.EventDone {
			m.finishStream()
			return m, nil
		}

		m.applyAgentEvent(typed.event)
		return m, waitForStreamEvent(typed.streamID, m.streamEvents)
	case streamDoneMsg:
		if typed.streamID != m.activeStreamID {
			return m, nil
		}
		m.finishStream()
	}

	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		if m.streaming {
			m.cancelActiveStream("Request cancelled by user")
			return m, nil
		}
		return m, tea.Quit
	}

	if isShortcutOverlayToggleKey(msg) {
		m.showShortcuts = !m.showShortcuts
		return m, nil
	}
	if m.showShortcuts {
		if msg.Key().Code == tea.KeyEsc {
			m.showShortcuts = false
		}
		return m, nil
	}

	if m.isSidebarEnabled() {
		switch msg.String() {
		case "tab":
			m.workspaceExpanded = !m.workspaceExpanded
			return m, nil
		case "shift+tab":
			m.workspaceExpanded = !m.workspaceExpanded
			return m, nil
		case "left":
			m.setSidebarCollapsed(m.sidebarFocusedSectionID(), true)
			return m, nil
		case "right":
			m.setSidebarCollapsed(m.sidebarFocusedSectionID(), false)
			return m, nil
		}
	}

	if m.pendingApproval != nil {
		key := strings.ToLower(msg.String())
		approved := key == "y" || key == "enter"
		if key == "n" {
			approved = false
		}
		if key == "y" || key == "n" || key == "enter" {
			select {
			case m.pendingApproval.respChan <- tools.ApprovalResult{Approved: approved}:
			default:
			}
			m.pendingApproval = nil
			m.agentState = AgentStateThinking
		}
		if msg.Key().Code == tea.KeyEsc {
			select {
			case m.pendingApproval.respChan <- tools.ApprovalResult{Approved: false, Reason: "cancelled"}:
			default:
			}
			m.pendingApproval = nil
			m.agentState = AgentStateThinking
		}
		return m, nil
	}

	if m.streaming {
		switch msg.Key().Code {
		case tea.KeyEsc:
			m.cancelActiveStream("Request cancelled by user")
			return m, nil
		case tea.KeyEnter:
			// Block new submission during stream
			return m, nil
		case tea.KeyPgUp:
			m.scrollBy(-m.chatHeight())
			return m, nil
		case tea.KeyPgDown:
			m.scrollBy(m.chatHeight())
			return m, nil
		}
		// Fall through: allow typing (runes, backspace, tab) during streaming
	}

	switch msg.Key().Code {
	case tea.KeyEsc:
		return m, nil
	case tea.KeyEnter:
		return m, m.submitInput()
	case tea.KeyBackspace:
		if len(m.inputRunes) > 0 {
			m.inputRunes = m.inputRunes[:len(m.inputRunes)-1]
		}
	case tea.KeyPgUp:
		m.scrollBy(-m.chatHeight())
	case tea.KeyPgDown:
		m.scrollBy(m.chatHeight())
	default:
		if msg.Key().Text != "" {
			m.inputRunes = append(m.inputRunes, []rune(msg.Key().Text)...)
		}
	}

	return m, nil
}

func (m *Model) submitInput() tea.Cmd {
	content := contracts.SanitizeFreeformText(string(m.inputRunes))
	if content == "" {
		return nil
	}

	m.appendMessage(MessageUser, content)
	m.addTokenEstimate(content)
	m.inputRunes = m.inputRunes[:0]
	m.scrollToBottom()

	if m.loop == nil {
		m.appendMessage(MessageSystem, "Agent loop is not configured")
		m.agentState = AgentStateError
		m.lastEvent = "Agent unavailable"
		m.agentState = AgentStateIdle
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	stream, err := m.loop.RunTurn(ctx, content)
	if err != nil {
		cancel()
		m.appendMessage(MessageSystem, fmt.Sprintf("start stream: %v", err))
		m.agentState = AgentStateError
		m.lastEvent = "Start failed"
		m.agentState = AgentStateIdle
		return nil
	}

	m.cancelStream = cancel
	m.streamEvents = stream
	m.streaming = true
	m.activeAssistantIx = -1
	m.activeTool = ""
	m.agentState = AgentStateThinking
	m.rotateThinkingPhrase(true)

	m.streamID++
	m.activeStreamID = m.streamID
	m.resetAgentStatus()

	return waitForStreamEvent(m.activeStreamID, m.streamEvents)
}

func waitForStreamEvent(streamID int, stream <-chan agent.Event) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-stream
		if !ok {
			return streamDoneMsg{streamID: streamID}
		}
		return streamEventMsg{streamID: streamID, event: event}
	}
}

func (m *Model) applyAgentEvent(event agent.Event) {
	switch event.Kind {
	case agent.EventThinking:
		m.agentState = AgentStateThinking
		m.activeTool = ""
		if m.thinkingPhrase == "" {
			m.rotateThinkingPhrase(true)
		}
	case agent.EventTextChunk:
		if m.activeAssistantIx < 0 || m.activeAssistantIx >= len(m.messages) || m.messages[m.activeAssistantIx].Kind != MessageAssistant {
			m.appendMessage(MessageAssistant, event.Content)
			m.activeAssistantIx = len(m.messages) - 1
		} else {
			m.messages[m.activeAssistantIx].Content += event.Content
		}
		m.addTokenEstimate(event.Content)
		m.agentState = AgentStateThinking
		m.activeTool = ""
		if m.thinkingPhrase == "" {
			m.rotateThinkingPhrase(true)
		}
	case agent.EventToolCallStart:
		name := safeToolName(event.ToolName)
		action := strings.TrimSpace(event.Content)
		if action == "" {
			action = defaultToolActionText
		}
		toolCallID := strings.TrimSpace(event.ToolCallID)
		if toolCallID == "" {
			toolCallID = fmt.Sprintf("tool-%d", len(m.activeTools)+1)
		}

		m.setAgentWorking(event.Role)
		argsHint := argsHintFromToolInput(name, event.ToolInput)
		m.setAgentLastAction(event.Role, name+" "+argsHint)
		m.addWorkItem(workItem{
			Seq:        m.nextWorkItemSeq(),
			Role:       event.Role,
			ToolName:   name,
			ArgsHint:   argsHint,
			Status:     "running",
			ToolCallID: toolCallID,
			StartedAt:  time.Now(),
		})
		m.appendMessage(MessageToolCall, formatToolRunningContent(name, action, 0))
		index := len(m.messages) - 1
		m.activeTools[toolCallID] = toolRunState{
			MessageIndex: index,
			StartedAt:    time.Now(),
			ToolName:     name,
			ToolCallID:   toolCallID,
			Input:        event.ToolInput,
			Action:       action,
		}
		m.addTokenEstimate(event.ToolInput)
		m.agentState = AgentStateToolRunning
		m.activeTool = name
		m.lastEvent = "Running tool"
	case agent.EventToolApprovalNeeded:
		if event.ApprovalResponseChan != nil {
			m.updateWorkItemStatus(event.ToolCallID, "blocked")
			preview := buildApprovalPreview(safeToolName(event.ToolName), event.ToolInput)
			m.pendingApproval = &pendingApprovalState{
				toolName: safeToolName(event.ToolName),
				input:    event.ToolInput,
				role:     event.Role,
				respChan: event.ApprovalResponseChan,
				preview:  preview,
			}
			m.setAgentWaitingApproval(event.Role)
			m.agentState = AgentStateAwaitingApproval
			roleName := event.Role.DisplayName()
			perm := strings.TrimSpace(event.Permission)
			if perm != "" {
				m.lastEvent = fmt.Sprintf("%s: approve %s (%s)?", roleName, safeToolName(event.ToolName), perm)
			} else {
				m.lastEvent = fmt.Sprintf("%s: approve %s?", roleName, safeToolName(event.ToolName))
			}
		}
	case agent.EventToolCallDone:
		toolCallID := strings.TrimSpace(event.ToolCallID)
		doneStatus := "done"
		if strings.TrimSpace(event.Content) != "" && (strings.Contains(strings.ToLower(event.Content), "error") || strings.Contains(event.Content, "denied")) {
			doneStatus = "failed"
		}
		m.updateWorkItemStatus(toolCallID, doneStatus)
		toolInput := event.ToolInput
		if state, ok := m.activeTools[toolCallID]; ok {
			toolInput = state.Input
			elapsed := time.Since(state.StartedAt)
			m.updateToolRunDone(state, event.Content, elapsed)
			delete(m.activeTools, toolCallID)
		} else {
			name := safeToolName(event.ToolName)
			m.appendMessage(MessageToolCall, formatToolDoneContent(name, event.Content, 0, 0))
		}
		m.setAgentLastAction(event.Role, event.ToolName+" "+argsHintFromToolInput(event.ToolName, toolInput))
		if doneStatus == "done" && (event.ToolName == "write_file" || event.ToolName == "edit_file") {
			m.addChangedFile(event.ToolName, toolInput, event.Role)
		}
		m.setAgentDone(event.Role)
		m.addTokenEstimate(event.Content)
		m.agentState = AgentStateThinking
		m.activeTool = ""
		if m.thinkingPhrase == "" {
			m.rotateThinkingPhrase(true)
		}
	case agent.EventError:
		message := strings.TrimSpace(event.Content)
		if message == "" {
			message = "Agent error"
		}
		m.appendMessage(MessageSystem, message)
		m.agentState = AgentStateError
		m.activeTool = ""
		m.lastEvent = message
	}

	m.scrollToBottom()
}

func (m *Model) updateToolRunDone(state toolRunState, resultText string, elapsed time.Duration) {
	if state.MessageIndex < 0 || state.MessageIndex >= len(m.messages) {
		return
	}
	resultText = strings.TrimSpace(resultText)
	estimatedTokens := estimateTokens(state.Input) + estimateTokens(resultText)
	m.messages[state.MessageIndex].Content = formatToolDoneContent(state.ToolName, resultText, estimatedTokens, elapsed)
}

func (m *Model) onActivityTick(now time.Time) {
	m.pulseFrame++

	if m.streaming && m.agentState == AgentStateThinking {
		if m.thinkingPhrase == "" {
			m.rotateThinkingPhrase(true)
		} else {
			m.thinkingTicksUntilSwap--
			if m.thinkingTicksUntilSwap <= 0 {
				m.rotateThinkingPhrase(false)
			}
		}
	}

	if len(m.activeTools) > 0 {
		for id, state := range m.activeTools {
			if state.MessageIndex < 0 || state.MessageIndex >= len(m.messages) {
				delete(m.activeTools, id)
				continue
			}
			elapsed := now.Sub(state.StartedAt)
			m.messages[state.MessageIndex].Content = formatToolRunningContent(state.ToolName, state.Action, elapsed)
		}
	}
}

func (m *Model) rotateThinkingPhrase(force bool) {
	if len(m.thinkingPhrases) == 0 {
		m.thinkingPhrase = "Brewing context..."
		m.lastEvent = m.thinkingPhrase
		m.thinkingTicksUntilSwap = thinkingMinTicks
		return
	}

	if !force && m.thinkingTicksUntilSwap > 0 {
		return
	}

	next := m.thinkingPhrases[m.rng.Intn(len(m.thinkingPhrases))]
	if len(m.thinkingPhrases) > 1 {
		for i := 0; i < 3 && next == m.thinkingPhrase; i++ {
			next = m.thinkingPhrases[m.rng.Intn(len(m.thinkingPhrases))]
		}
	}

	m.thinkingPhrase = next
	m.lastEvent = next
	m.thinkingTicksUntilSwap = thinkingMinTicks + m.rng.Intn(thinkingMaxTicks-thinkingMinTicks+1)
}

func (m *Model) currentInputIndicator() string {
	idle := []string{"·", "─", "·", " "}
	busy := []string{"▸", "◆", "▸", "─"}

	if m.streaming {
		return busy[m.pulseFrame%len(busy)]
	}
	return idle[m.pulseFrame%len(idle)]
}

func formatToolRunningContent(toolName, action string, elapsed time.Duration) string {
	action = strings.TrimSpace(action)
	if action == "" {
		action = defaultToolActionText
	}
	return fmt.Sprintf("running %s %s · %s", safeToolName(toolName), action, formatElapsed(elapsed))
}

func formatToolDoneContent(toolName, result string, tokens int, elapsed time.Duration) string {
	name := safeToolName(toolName)
	summary := strings.TrimSpace(result)
	if summary == "" {
		summary = "completed"
	}
	return fmt.Sprintf("%s · %s tokens · %s", name, formatCompactTokens(tokens), formatElapsed(elapsed))
}

func formatCompactTokens(count int) string {
	if count < 0 {
		count = 0
	}
	if count < 1000 {
		return fmt.Sprintf("%d", count)
	}
	value := float64(count) / 1000
	if value >= 10 {
		return fmt.Sprintf("%.0fk", value)
	}
	return fmt.Sprintf("%.1fk", value)
}

func formatElapsed(elapsed time.Duration) string {
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed < time.Second {
		return fmt.Sprintf("%dms", elapsed.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", elapsed.Seconds())
}

func safeToolName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "tool_call"
	}
	return name
}

// argsHintFromToolInput returns a short hint from tool JSON input (path, pattern, etc.).
func argsHintFromToolInput(toolName, input string) string {
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(input), &m); err != nil {
		return truncateStr(input, ArgsHintMaxLen)
	}
	var parts []string
	switch strings.ToLower(toolName) {
	case "read_file", "write_file", "edit_file":
		if p, ok := m["path"]; ok {
			if s, ok := p.(string); ok && s != "" {
				parts = append(parts, truncateStr(s, 40))
			}
		}
	case "list_dir":
		if p, ok := m["path"]; ok {
			if s, ok := p.(string); ok && s != "" {
				parts = append(parts, truncateStr(s, 30))
			} else {
				parts = append(parts, ".")
			}
		} else {
			parts = append(parts, ".")
		}
	case "grep":
		if pat, ok := m["pattern"]; ok {
			if s, ok := pat.(string); ok && s != "" {
				parts = append(parts, truncateStr(s, 25))
			}
		}
		if path, ok := m["path"]; ok {
			if s, ok := path.(string); ok && s != "" {
				parts = append(parts, "in "+truncateStr(s, 20))
			}
		}
	default:
		return truncateStr(input, ArgsHintMaxLen)
	}
	hint := strings.Join(parts, " ")
	return truncateStr(hint, ArgsHintMaxLen)
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// buildApprovalPreview parses tool input and builds a safe preview for write_file/edit_file.
func buildApprovalPreview(toolName, input string) *approvalPreview {
	switch strings.ToLower(toolName) {
	case "write_file":
		var p struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal([]byte(input), &p); err != nil {
			return &approvalPreview{ToolName: toolName, Summary: "parse error"}
		}
		size := len(p.Content)
		op := "create"
		// We don't know if file exists; use "write" to be safe
		if size > 0 {
			op = "write"
		}
		summary := fmt.Sprintf("%s, %d bytes", op, size)
		lines := strings.Split(p.Content, "\n")
		var buf strings.Builder
		total := 0
		for i, line := range lines {
			if i >= PreviewMaxLines || total >= PreviewMaxTotalChars {
				buf.WriteString("\n(+more truncated)")
				break
			}
			trunc := line
			if len(trunc) > PreviewMaxCharsPerLine {
				trunc = trunc[:PreviewMaxCharsPerLine-3] + "..."
			}
			buf.WriteString(trunc)
			buf.WriteString("\n")
			total += len(trunc) + 1
		}
		return &approvalPreview{
			ToolName:       toolName,
			Path:           p.Path,
			Summary:        summary,
			ContentPreview: buf.String(),
		}
	case "edit_file":
		var p struct {
			Path      string `json:"path"`
			OldString string `json:"old_string"`
			NewString string `json:"new_string"`
		}
		if err := json.Unmarshal([]byte(input), &p); err != nil {
			return &approvalPreview{ToolName: toolName, Summary: "parse error"}
		}
		oldTrunc := truncateStr(p.OldString, PreviewMaxCharsPerLine)
		newTrunc := truncateStr(p.NewString, PreviewMaxCharsPerLine)
		return &approvalPreview{
			ToolName:   toolName,
			Path:       p.Path,
			Summary:    "replace",
			OldSnippet: oldTrunc,
			NewSnippet: newTrunc,
		}
	default:
		return &approvalPreview{ToolName: toolName, Summary: truncateStr(input, 80)}
	}
}

func estimateTokens(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	runes := utf8.RuneCountInString(text)
	return (runes + 3) / 4
}

func (m *Model) addTokenEstimate(text string) {
	m.totalTokens += estimateTokens(text)
}

func (m *Model) cancelActiveStream(reason string) {
	if !m.streaming {
		return
	}

	if m.cancelStream != nil {
		m.cancelStream()
		m.cancelStream = nil
	}

	for id, state := range m.activeTools {
		if state.MessageIndex >= 0 && state.MessageIndex < len(m.messages) {
			m.messages[state.MessageIndex].Content = fmt.Sprintf("error %s cancelled", state.ToolName)
		}
		delete(m.activeTools, id)
	}

	m.streaming = false
	m.streamEvents = nil
	m.activeStreamID = 0
	m.streamID++
	m.activeAssistantIx = -1
	m.agentState = AgentStateIdle
	m.activeTool = ""
	m.thinkingPhrase = ""
	m.thinkingTicksUntilSwap = 0
	m.lastEvent = "Ready"
	if strings.TrimSpace(reason) != "" {
		m.appendMessage(MessageSystem, reason)
	}
	m.scrollToBottom()
}

func (m *Model) finishStream() {
	if m.cancelStream != nil {
		m.cancelStream()
		m.cancelStream = nil
	}

	m.streaming = false
	m.streamEvents = nil
	m.activeStreamID = 0
	m.activeAssistantIx = -1
	m.activeTool = ""
	m.agentState = AgentStateIdle
	m.thinkingPhrase = ""
	m.thinkingTicksUntilSwap = 0
	m.lastEvent = "Ready"
	m.scrollToBottom()
}

func (m *Model) appendMessage(kind MessageKind, content string) {
	m.messages = append(m.messages, Message{
		Kind:      kind,
		Content:   content,
		Timestamp: time.Now(),
	})
}

func (m *Model) scrollBy(delta int) {
	m.chatScroll += delta
	m.clampScroll()
}

func (m *Model) scrollToBottom() {
	m.chatScroll = m.maxScroll()
}

func (m *Model) clampScroll() {
	if m.chatScroll < 0 {
		m.chatScroll = 0
	}
	maxScroll := m.maxScroll()
	if m.chatScroll > maxScroll {
		m.chatScroll = maxScroll
	}
}

func (m *Model) maxScroll() int {
	_, chatWidth, _ := m.layoutDimensions()
	lines := m.chatLines(chatWidth)
	maxScroll := len(lines) - m.chatHeight()
	if maxScroll < 0 {
		return 0
	}
	return maxScroll
}

func (m *Model) chatHeight() int {
	// header(2) + input border box(3) + help with top border(2) = 7 non-chat lines
	h := m.height - 7
	if h < 1 {
		return 1
	}
	return h
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *Model) isSidebarEnabled() bool {
	_, _, sidebarWidth := m.layoutDimensions()
	return sidebarWidth > 0
}

func (m *Model) sidebarSectionOrder() []string {
	return []string{
		sidebarSectionAgents,
		sidebarSectionTasks,
		sidebarSectionChanges,
		sidebarSectionSession,
		sidebarSectionRuntime,
		sidebarSectionTools,
		sidebarSectionKeys,
	}
}

func (m *Model) sidebarFocusedSectionID() string {
	order := m.sidebarSectionOrder()
	if len(order) == 0 {
		return ""
	}
	index := m.sidebarFocus % len(order)
	if index < 0 {
		index += len(order)
	}
	return order[index]
}

func (m *Model) cycleSidebarFocus(delta int) {
	order := m.sidebarSectionOrder()
	if len(order) == 0 {
		m.sidebarFocus = 0
		return
	}
	m.sidebarFocus = (m.sidebarFocus + delta) % len(order)
	if m.sidebarFocus < 0 {
		m.sidebarFocus += len(order)
	}
}

func (m *Model) setSidebarCollapsed(sectionID string, collapsed bool) {
	if strings.TrimSpace(sectionID) == "" {
		return
	}
	if m.sidebarCollapsed == nil {
		m.sidebarCollapsed = map[string]bool{}
	}
	m.sidebarCollapsed[sectionID] = collapsed
}

func (m *Model) handleMouseClick(msg tea.MouseClickMsg) {
	if m.showShortcuts {
		return
	}
	mouse := msg.Mouse()
	if mouse.Button != tea.MouseLeft {
		return
	}

	sectionID, ok := m.sidebarSectionAtMouse(mouse)
	if !ok {
		return
	}

	m.setSidebarFocusBySectionID(sectionID)
	m.setSidebarCollapsed(sectionID, !m.sidebarCollapsed[sectionID])
	m.sidebarHoverSectionID = sectionID
}

func (m *Model) handleMouseMotion(msg tea.MouseMotionMsg) {
	if m.showShortcuts {
		m.sidebarHoverSectionID = ""
		return
	}

	sectionID, ok := m.sidebarSectionAtMouse(msg.Mouse())
	if !ok {
		m.sidebarHoverSectionID = ""
		return
	}
	m.sidebarHoverSectionID = sectionID
}

func (m *Model) sidebarSectionAtMouse(mouse tea.Mouse) (string, bool) {
	sidebarX, sidebarY, sidebarWidth, sidebarHeight, ok := m.sidebarBounds()
	if !ok {
		return "", false
	}

	if mouse.X < sidebarX || mouse.X >= sidebarX+sidebarWidth || mouse.Y < sidebarY || mouse.Y >= sidebarY+sidebarHeight {
		return "", false
	}

	row := mouse.Y - sidebarY
	return m.sidebarSectionIDAtRow(row)
}

func (m *Model) sidebarBounds() (x, y, width, height int, ok bool) {
	chatPanelWidth, _, sidebarWidth := m.layoutDimensions()
	if sidebarWidth <= 0 {
		return 0, 0, 0, 0, false
	}
	// Header is 2 lines; main area (chat+sidebar) starts at row 2
	headerLines := 2
	return chatPanelWidth + sidebarGapWidth, headerLines, sidebarWidth, m.chatHeight(), true
}

func (m *Model) setSidebarFocusBySectionID(sectionID string) {
	target := strings.TrimSpace(sectionID)
	if target == "" {
		return
	}

	order := m.sidebarSectionOrder()
	for idx, current := range order {
		if current == target {
			m.sidebarFocus = idx
			return
		}
	}
}

// SidebarUIState returns the current sidebar UI state for persistence.
func (m *Model) SidebarUIState() UIState {
	return normalizeUIState(UIState{
		SidebarFocus:      m.sidebarFocus,
		SidebarCollapsed:  m.sidebarCollapsed,
		WorkspaceExpanded: m.workspaceExpanded,
	})
}

func (m *Model) applyInitialUIState(state UIState) {
	normalized := normalizeUIState(state)
	m.sidebarFocus = normalized.SidebarFocus
	m.sidebarCollapsed = normalized.SidebarCollapsed
	m.workspaceExpanded = normalized.WorkspaceExpanded
}

func isShortcutOverlayToggleKey(msg tea.KeyPressMsg) bool {
	text := strings.TrimSpace(msg.Key().Text)
	return text == "?" || msg.String() == "?"
}

func defaultSidebarCollapsedState() map[string]bool {
	return map[string]bool{
		sidebarSectionSession: false,
		sidebarSectionRuntime: false,
		sidebarSectionTasks:   false,
		sidebarSectionChanges: false,
		sidebarSectionTools:   false,
		sidebarSectionAgents:  false,
		sidebarSectionKeys:    false,
	}
}

func defaultAgentStatus() map[agent.AgentRole]agent.AgentState {
	return map[agent.AgentRole]agent.AgentState{
		agent.RoleConductor:  agent.AgentStateIdle,
		agent.RoleRepoScout:  agent.AgentStateIdle,
		agent.RolePatchSmith: agent.AgentStateIdle,
		agent.RoleReviewer:   agent.AgentStateIdle,
	}
}

func (m *Model) resetAgentStatus() {
	m.agentStatus = defaultAgentStatus()
}

func (m *Model) setAgentWorking(role agent.AgentRole) {
	if m.agentStatus == nil {
		m.agentStatus = defaultAgentStatus()
	}
	if role != "" {
		m.agentStatus[role] = agent.AgentStateWorking
	}
}

func (m *Model) setAgentWaitingApproval(role agent.AgentRole) {
	if m.agentStatus == nil {
		m.agentStatus = defaultAgentStatus()
	}
	if role != "" {
		m.agentStatus[role] = agent.AgentStateWaitingApproval
	}
}

func (m *Model) setAgentDone(role agent.AgentRole) {
	if m.agentStatus == nil {
		m.agentStatus = defaultAgentStatus()
	}
	if role != "" {
		m.agentStatus[role] = agent.AgentStateDone
	}
}

func (m *Model) setAgentLastAction(role agent.AgentRole, action string) {
	if m.agentLastAction == nil {
		m.agentLastAction = make(map[agent.AgentRole]string)
	}
	if role != "" && action != "" {
		m.agentLastAction[role] = truncateStr(action, ArgsHintMaxLen+20)
	}
}

func (m *Model) nextWorkItemSeq() int64 {
	m.workItemSeq++
	return m.workItemSeq
}

func (m *Model) addWorkItem(w workItem) {
	m.workItems = append([]workItem{w}, m.workItems...)
	if len(m.workItems) > MaxTasksShown {
		m.workItems = m.workItems[:MaxTasksShown]
	}
}

func (m *Model) updateWorkItemStatus(toolCallID, status string) {
	for i := range m.workItems {
		if m.workItems[i].ToolCallID == toolCallID {
			m.workItems[i].Status = status
			return
		}
	}
}

func (m *Model) addChangedFile(toolName, input string, role agent.AgentRole) {
	var path string
	var change string
	var params map[string]interface{}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return
	}
	if p, ok := params["path"]; ok {
		if s, ok := p.(string); ok {
			path = s
		}
	}
	if path == "" {
		return
	}
	switch toolName {
	case "write_file":
		change = "touched" // could be "created" if we checked existence; keep simple
	case "edit_file":
		change = "modified"
	default:
		change = "touched"
	}
	for i := range m.changedFiles {
		if m.changedFiles[i].Path == path {
			m.changedFiles[i].Change = change
			m.changedFiles[i].Role = role
			return
		}
	}
	m.changedFiles = append(m.changedFiles, changedFile{Path: path, Change: change, Role: role})
	if len(m.changedFiles) > MaxChangedShown {
		m.changedFiles = m.changedFiles[:MaxChangedShown]
	}
}

func normalizeUIState(state UIState) UIState {
	order := []string{
		sidebarSectionAgents,
		sidebarSectionTasks,
		sidebarSectionChanges,
		sidebarSectionSession,
		sidebarSectionRuntime,
		sidebarSectionTools,
		sidebarSectionKeys,
	}

	collapsed := defaultSidebarCollapsedState()
	if state.SidebarCollapsed != nil {
		for _, sectionID := range order {
			if value, ok := state.SidebarCollapsed[sectionID]; ok {
				collapsed[sectionID] = value
			}
		}
	}

	focus := state.SidebarFocus
	if len(order) > 0 {
		focus = focus % len(order)
		if focus < 0 {
			focus += len(order)
		}
	} else {
		focus = 0
	}

	return UIState{
		SidebarFocus:      focus,
		SidebarCollapsed:  collapsed,
		WorkspaceExpanded: state.WorkspaceExpanded,
	}
}

func defaultThinkingPhrases() []string {
	return []string{
		"Brewing context...",
		"Composing reply...",
		"Sauteing the context...",
		"Unraveling intent...",
		"Connecting dots...",
		"Weaving a response...",
		"Tracing dependencies...",
		"Shaping the draft...",
		"Refining arguments...",
		"Syncing clues...",
		"Untangling edge cases...",
		"Balancing tradeoffs...",
		"Aligning constraints...",
		"Gathering signals...",
		"Polishing the answer...",
		"Threading context...",
		"Reconciling details...",
		"Mapping the next step...",
		"Distilling the core...",
		"Stitching it together...",
	}
}
