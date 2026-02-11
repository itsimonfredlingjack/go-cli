package tui

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/codegentic/codegentic/internal/agent"
	"github.com/codegentic/codegentic/internal/cli/contracts"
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

	pulseFrame             int
	thinkingPhrase         string
	thinkingTicksUntilSwap int
	thinkingPhrases        []string
	rng                    *rand.Rand

	appName     string
	modelName   string
	sessionName string

	sidebarFocus          int
	sidebarCollapsed      map[string]bool
	sidebarHoverSectionID string
	showShortcuts         bool

	loop            agent.Loop
	theme           styles.Theme
	messageRenderer components.MessageRenderer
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
		sidebarFocus:      0,
		sidebarCollapsed:  defaultSidebarCollapsedState(),
		showShortcuts:     false,
		loop:              opts.Loop,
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
			m.cycleSidebarFocus(1)
			return m, nil
		case "shift+tab":
			m.cycleSidebarFocus(-1)
			return m, nil
		case "left":
			m.setSidebarCollapsed(m.sidebarFocusedSectionID(), true)
			return m, nil
		case "right":
			m.setSidebarCollapsed(m.sidebarFocusedSectionID(), false)
			return m, nil
		}
	}

	if m.streaming {
		switch msg.Key().Code {
		case tea.KeyEsc:
			m.cancelActiveStream("Request cancelled by user")
		case tea.KeyPgUp:
			m.scrollBy(-m.chatHeight())
		case tea.KeyPgDown:
			m.scrollBy(m.chatHeight())
		}
		return m, nil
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
	case agent.EventToolCallDone:
		toolCallID := strings.TrimSpace(event.ToolCallID)
		if state, ok := m.activeTools[toolCallID]; ok {
			elapsed := time.Since(state.StartedAt)
			m.updateToolRunDone(state, event.Content, elapsed)
			delete(m.activeTools, toolCallID)
		} else {
			name := safeToolName(event.ToolName)
			m.appendMessage(MessageToolCall, formatToolDoneContent(name, event.Content, 0, 0))
		}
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
	return chatPanelWidth + sidebarGapWidth, 1, sidebarWidth, m.chatHeight(), true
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
		SidebarFocus:     m.sidebarFocus,
		SidebarCollapsed: m.sidebarCollapsed,
	})
}

func (m *Model) applyInitialUIState(state UIState) {
	normalized := normalizeUIState(state)
	m.sidebarFocus = normalized.SidebarFocus
	m.sidebarCollapsed = normalized.SidebarCollapsed
}

func isShortcutOverlayToggleKey(msg tea.KeyPressMsg) bool {
	text := strings.TrimSpace(msg.Key().Text)
	return text == "?" || msg.String() == "?"
}

func defaultSidebarCollapsedState() map[string]bool {
	return map[string]bool{
		sidebarSectionSession: false,
		sidebarSectionRuntime: false,
		sidebarSectionTools:   false,
		sidebarSectionKeys:    false,
	}
}

func normalizeUIState(state UIState) UIState {
	order := []string{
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
		SidebarFocus:     focus,
		SidebarCollapsed: collapsed,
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
