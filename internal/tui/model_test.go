package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/codegentic/codegentic/internal/agent"
)

type stubLoop struct {
	runFn     func(ctx context.Context, userText string) (<-chan agent.Event, error)
	callCount int
	lastInput string
}

func (s *stubLoop) RunTurn(ctx context.Context, userText string) (<-chan agent.Event, error) {
	s.callCount++
	s.lastInput = userText
	if s.runFn != nil {
		return s.runFn(ctx, userText)
	}
	return nil, errors.New("runFn not configured")
}

func TestWhenEnterIsPressedWithInputItShouldStartStreamingAndAppendUserMessage(t *testing.T) {
	loop := &stubLoop{
		runFn: func(ctx context.Context, _ string) (<-chan agent.Event, error) {
			out := make(chan agent.Event)
			go func() {
				<-ctx.Done()
				close(out)
			}()
			return out, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})

	model.Update(initMsg{})
	model.Update(tea.KeyPressMsg(tea.Key{Text: "h", Code: 'h'}))
	model.Update(tea.KeyPressMsg(tea.Key{Text: "i", Code: 'i'}))
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	if cmd == nil {
		t.Fatalf("expected stream command")
	}
	if !model.streaming {
		t.Fatalf("expected streaming to be true")
	}
	if loop.callCount != 1 {
		t.Fatalf("expected one RunTurn call, got %d", loop.callCount)
	}
	if loop.lastInput != "hi" {
		t.Fatalf("expected loop input hi, got %q", loop.lastInput)
	}
	if model.agentState != AgentStateThinking {
		t.Fatalf("expected thinking state, got %s", model.agentState)
	}
	if len(model.messages) != 2 {
		t.Fatalf("expected 2 messages (system + user), got %d", len(model.messages))
	}
	if model.messages[1].Kind != MessageUser {
		t.Fatalf("expected second message to be user, got %s", model.messages[1].Kind)
	}
	if model.messages[1].Content != "hi" {
		t.Fatalf("expected user content to match input, got %q", model.messages[1].Content)
	}
	if model.totalTokens == 0 {
		t.Fatalf("expected token counter to increase on user input")
	}
}

func TestWhenInputContainsUnsafeControlRunesItShouldSanitizeBeforeSendingToLoop(t *testing.T) {
	loop := &stubLoop{
		runFn: func(ctx context.Context, _ string) (<-chan agent.Event, error) {
			out := make(chan agent.Event)
			go func() {
				<-ctx.Done()
				close(out)
			}()
			return out, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})

	model.Update(initMsg{})
	model.inputRunes = []rune("  hi\x00 there\x1f  ")
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	if cmd == nil {
		t.Fatalf("expected stream command")
	}
	if loop.callCount != 1 {
		t.Fatalf("expected one RunTurn call, got %d", loop.callCount)
	}
	if loop.lastInput != "hi there" {
		t.Fatalf("expected sanitized loop input, got %q", loop.lastInput)
	}
	if model.messages[1].Content != "hi there" {
		t.Fatalf("expected sanitized user message content, got %q", model.messages[1].Content)
	}
}

func TestWhenScrollingBeyondBoundsItShouldClampOffset(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.height = 6
	model.width = 80
	model.Update(initMsg{})

	for i := 0; i < 20; i++ {
		model.appendMessage(MessageUser, "line")
	}

	model.scrollBy(10_000)
	if model.chatScroll != model.maxScroll() {
		t.Fatalf("expected chatScroll to clamp to max (%d), got %d", model.maxScroll(), model.chatScroll)
	}

	model.scrollBy(-10_000)
	if model.chatScroll != 0 {
		t.Fatalf("expected chatScroll to clamp to 0, got %d", model.chatScroll)
	}
}

func TestWhenChatRendersMultipleMessagesItShouldInsertBlankSeparatorAfterAssistant(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 80
	model.appendMessage(MessageUser, "first")
	model.appendMessage(MessageAssistant, "second")
	model.appendMessage(MessageUser, "third")

	chatWidth := model.width - 2
	if chatWidth < 1 {
		chatWidth = 1
	}
	lines := model.chatLines(chatWidth)
	foundBlank := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			foundBlank = true
			break
		}
	}
	if !foundBlank {
		t.Fatalf("expected blank separator row after assistant message")
	}
}

func TestWhenStreamingIsActiveItShouldBlockAdditionalEnterSubmissions(t *testing.T) {
	loop := &stubLoop{
		runFn: func(ctx context.Context, _ string) (<-chan agent.Event, error) {
			out := make(chan agent.Event)
			go func() {
				<-ctx.Done()
				close(out)
			}()
			return out, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})
	model.Update(tea.KeyPressMsg(tea.Key{Text: "h", Code: 'h'}))
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	beforeMessages := len(model.messages)

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	if loop.callCount != 1 {
		t.Fatalf("expected one RunTurn call while streaming, got %d", loop.callCount)
	}
	if len(model.messages) != beforeMessages {
		t.Fatalf("expected no additional chat message while streaming, got %d -> %d", beforeMessages, len(model.messages))
	}
	for _, message := range model.messages {
		if message.Kind == MessageSystem && strings.Contains(message.Content, "Busy, press Esc to cancel") {
			t.Fatalf("busy hint should not render as a system chat message")
		}
	}
}

func TestWhenCtrlCIsPressedDuringStreamingItShouldCancelWithoutQuitting(t *testing.T) {
	loop := &stubLoop{
		runFn: func(ctx context.Context, _ string) (<-chan agent.Event, error) {
			out := make(chan agent.Event)
			go func() {
				<-ctx.Done()
				close(out)
			}()
			return out, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})
	model.Update(tea.KeyPressMsg(tea.Key{Text: "h", Code: 'h'}))
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))

	if cmd != nil {
		t.Fatalf("expected nil command while cancelling active stream")
	}
	if model.streaming {
		t.Fatalf("expected streaming to be false after cancel")
	}
	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle state after cancel, got %s", model.agentState)
	}
	last := model.messages[len(model.messages)-1]
	if last.Kind != MessageSystem || last.Content != "Request cancelled by user" {
		t.Fatalf("expected cancellation system message, got %s %q", last.Kind, last.Content)
	}
}

func TestWhenEscapeIsPressedDuringStreamingItShouldCancelStream(t *testing.T) {
	loop := &stubLoop{
		runFn: func(ctx context.Context, _ string) (<-chan agent.Event, error) {
			out := make(chan agent.Event)
			go func() {
				<-ctx.Done()
				close(out)
			}()
			return out, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})
	model.Update(tea.KeyPressMsg(tea.Key{Text: "h", Code: 'h'}))
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))

	if model.streaming {
		t.Fatalf("expected stream to be cancelled on escape")
	}
	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle state after escape cancel, got %s", model.agentState)
	}
}

func TestWhenCtrlCIsPressedInIdleItShouldQuit(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})

	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: 'c', Mod: tea.ModCtrl}))
	if cmd == nil {
		t.Fatalf("expected quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg")
	}
}

func TestWhenQuestionMarkIsPressedItShouldToggleShortcutsOverlay(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})

	if model.showShortcuts {
		t.Fatalf("expected shortcuts overlay to be closed initially")
	}

	model.Update(tea.KeyPressMsg(tea.Key{Text: "?", Code: '?'}))
	if !model.showShortcuts {
		t.Fatalf("expected shortcuts overlay to open")
	}

	model.Update(tea.KeyPressMsg(tea.Key{Text: "?", Code: '?'}))
	if model.showShortcuts {
		t.Fatalf("expected shortcuts overlay to close")
	}
}

func TestWhenShortcutsOverlayIsOpenItShouldIgnoreTypingAndCloseOnEscape(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.showShortcuts = true

	model.Update(tea.KeyPressMsg(tea.Key{Text: "a", Code: 'a'}))
	if len(model.inputRunes) != 0 {
		t.Fatalf("expected typing to be ignored while overlay is open")
	}
	if !model.showShortcuts {
		t.Fatalf("expected overlay to remain open after regular keypress")
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	if model.showShortcuts {
		t.Fatalf("expected overlay to close on escape")
	}
}

func TestWhenSidebarHeaderIsClickedItShouldFocusSectionAndToggleCollapsedState(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24

	sidebarX, sidebarY, _, sidebarHeight, ok := model.sidebarBounds()
	if !ok {
		t.Fatalf("expected sidebar bounds in wide mode")
	}
	agentsHeaderRow, ok := model.sidebarHeaderRow(sidebarSectionAgents)
	if !ok {
		t.Fatalf("expected agents header row")
	}
	if agentsHeaderRow >= sidebarHeight {
		t.Fatalf("agents header row %d must be within visible sidebar height %d", agentsHeaderRow, sidebarHeight)
	}

	model.Update(tea.MouseClickMsg{
		X:      sidebarX + 2,
		Y:      sidebarY + agentsHeaderRow,
		Button: tea.MouseLeft,
	})
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionAgents {
		t.Fatalf("expected focus on agents after click, got %q", got)
	}
	if !model.sidebarCollapsed[sidebarSectionAgents] {
		t.Fatalf("expected agents to collapse on first click")
	}

	model.Update(tea.MouseClickMsg{
		X:      sidebarX + 2,
		Y:      sidebarY + agentsHeaderRow,
		Button: tea.MouseLeft,
	})
	if model.sidebarCollapsed[sidebarSectionAgents] {
		t.Fatalf("expected agents to expand on second click")
	}
}

func TestWhenSidebarHeaderIsClickedInNarrowModeItShouldDoNothing(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 60
	model.height = 24

	model.Update(tea.MouseClickMsg{
		X:      10,
		Y:      2,
		Button: tea.MouseLeft,
	})
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionAgents {
		t.Fatalf("expected focus to remain agents in narrow mode (no sidebar), got %q", got)
	}
	if model.sidebarCollapsed[sidebarSectionAgents] {
		t.Fatalf("expected agents collapse state unchanged in narrow mode")
	}
}

func TestWhenMouseMovesAcrossSidebarHeadersItShouldTrackAndClearHoverState(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 30

	sidebarX, sidebarY, _, _, ok := model.sidebarBounds()
	if !ok {
		t.Fatalf("expected sidebar bounds in wide mode")
	}
	sessionHeaderRow, ok := model.sidebarHeaderRow(sidebarSectionSession)
	if !ok {
		t.Fatalf("expected session header row")
	}

	model.Update(tea.MouseMotionMsg{
		X:      sidebarX + 2,
		Y:      sidebarY + sessionHeaderRow,
		Button: tea.MouseNone,
	})
	if model.sidebarHoverSectionID != sidebarSectionSession {
		t.Fatalf("expected session hover state, got %q", model.sidebarHoverSectionID)
	}

	model.Update(tea.MouseMotionMsg{
		X:      0,
		Y:      0,
		Button: tea.MouseNone,
	})
	if model.sidebarHoverSectionID != "" {
		t.Fatalf("expected hover state to clear outside sidebar, got %q", model.sidebarHoverSectionID)
	}
}

func TestWhenTextChunksArriveItShouldGrowSingleAssistantMessage(t *testing.T) {
	streamEvents := make(chan agent.Event, 5)
	streamEvents <- agent.Event{Kind: agent.EventThinking, Content: "Reasoning"}
	streamEvents <- agent.Event{Kind: agent.EventTextChunk, Content: "hel"}
	streamEvents <- agent.Event{Kind: agent.EventTextChunk, Content: "lo"}
	streamEvents <- agent.Event{Kind: agent.EventDone}
	close(streamEvents)

	loop := &stubLoop{
		runFn: func(_ context.Context, _ string) (<-chan agent.Event, error) {
			return streamEvents, nil
		},
	}
	model := NewModel(Options{Loop: loop, RandomSeed: 1})
	model.Update(initMsg{})
	model.Update(tea.KeyPressMsg(tea.Key{Text: "h", Code: 'h'}))
	_, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))

	for cmd != nil {
		msg := cmd()
		_, cmd = model.Update(msg)
	}

	if model.agentState != AgentStateIdle {
		t.Fatalf("expected idle state, got %s", model.agentState)
	}

	assistantCount := 0
	for _, message := range model.messages {
		if message.Kind == MessageAssistant {
			assistantCount++
			if message.Content != "hello" {
				t.Fatalf("expected assistant message content hello, got %q", message.Content)
			}
		}
	}
	if assistantCount != 1 {
		t.Fatalf("expected exactly one assistant message, got %d", assistantCount)
	}
}

func TestWhenThinkingEventArrivesItShouldNotAppendThinkingSystemMessage(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.Update(initMsg{})
	before := len(model.messages)

	model.applyAgentEvent(agent.Event{Kind: agent.EventThinking, Content: "Reasoning"})

	if len(model.messages) != before {
		t.Fatalf("expected no new chat message for thinking events")
	}
	if model.agentState != AgentStateThinking {
		t.Fatalf("expected thinking state, got %s", model.agentState)
	}
	if model.lastEvent == "" {
		t.Fatalf("expected rotating thinking phrase in header")
	}
}

func TestWhenToolRunsItShouldUpdateSameRowLiveAndFinalizeWithStats(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.Update(initMsg{})

	start := agent.Event{
		Kind:       agent.EventToolCallStart,
		ToolCallID: "tool-1",
		ToolName:   "read_file",
		ToolInput:  "main.go",
		Content:    "scanning file",
	}
	model.applyAgentEvent(start)

	if len(model.messages) != 2 {
		t.Fatalf("expected one tool message, got %d messages", len(model.messages))
	}
	first := model.messages[1]
	if first.Kind != MessageToolCall {
		t.Fatalf("expected tool call message kind, got %s", first.Kind)
	}

	state := model.activeTools["tool-1"]
	state.StartedAt = time.Now().Add(-340 * time.Millisecond)
	model.activeTools["tool-1"] = state
	model.onActivityTick(time.Now())

	updated := model.messages[1].Content
	if !strings.Contains(updated, "running read_file") {
		t.Fatalf("expected live running content, got %q", updated)
	}
	if !strings.Contains(updated, "ms") {
		t.Fatalf("expected elapsed milliseconds in live tool message, got %q", updated)
	}

	model.applyAgentEvent(agent.Event{
		Kind:       agent.EventToolCallDone,
		ToolCallID: "tool-1",
		ToolName:   "read_file",
		Content:    "loaded 2 files",
	})

	if len(model.messages) != 2 {
		t.Fatalf("expected same row to be updated in place")
	}
	final := model.messages[1].Content
	if !strings.Contains(final, "read_file") || !strings.Contains(final, "tokens") {
		t.Fatalf("expected final summary with stats, got %q", final)
	}
	if _, ok := model.activeTools["tool-1"]; ok {
		t.Fatalf("expected tool to be removed from active map")
	}
}

func TestWhenActivityTicksItShouldRotateThinkingPhrase(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.streaming = true
	model.agentState = AgentStateThinking
	model.thinkingPhrases = []string{"Brewing context...", "Composing reply..."}
	model.thinkingPhrase = "Brewing context..."
	model.lastEvent = "Brewing context..."
	model.thinkingTicksUntilSwap = 1

	model.onActivityTick(time.Now())

	if model.lastEvent == "Brewing context..." {
		t.Fatalf("expected thinking phrase to rotate")
	}
}

func TestWhenIndicatorsRenderItShouldUseDifferentIdleAndStreamingGlyphs(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.pulseFrame = 1
	idle := model.currentInputIndicator()
	if idle == "" {
		t.Fatalf("expected idle indicator")
	}

	model.streaming = true
	busy := model.currentInputIndicator()
	if busy == "" {
		t.Fatalf("expected busy indicator")
	}
	if idle == busy {
		t.Fatalf("expected different idle and busy indicators")
	}
}

func TestWhenModelReceivesInitialUIStateItShouldApplyNormalizedSidebarValues(t *testing.T) {
	model := NewModel(Options{
		RandomSeed: 1,
		InitialUI: UIState{
			SidebarFocus: 9,
			SidebarCollapsed: map[string]bool{
				sidebarSectionRuntime: true,
				"unknown":             true,
			},
		},
	})

	state := model.SidebarUIState()
	// With 7 sections (session,runtime,tasks,changes,tools,agents,keys), 9 % 7 = 2 (tasks)
	if state.SidebarFocus != 2 {
		t.Fatalf("expected normalized focus 2, got %d", state.SidebarFocus)
	}
	if !state.SidebarCollapsed[sidebarSectionRuntime] {
		t.Fatalf("expected runtime section collapsed from initial state")
	}
	if state.SidebarCollapsed[sidebarSectionSession] {
		t.Fatalf("expected session section to remain expanded")
	}
	if _, ok := state.SidebarCollapsed["unknown"]; ok {
		t.Fatalf("expected unknown section key to be discarded")
	}
}

func TestWhenSidebarUIStateIsReturnedItShouldProvideDefensiveCopy(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})

	state := model.SidebarUIState()
	state.SidebarCollapsed[sidebarSectionRuntime] = true

	again := model.SidebarUIState()
	if again.SidebarCollapsed[sidebarSectionRuntime] {
		t.Fatalf("expected model state to be unchanged by external mutation")
	}
}
