package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/codegentic/codegentic/internal/tui/components"
	"github.com/codegentic/codegentic/internal/tui/styles"
)

func TestWhenViewportIsWideItShouldEnableSidebarLayout(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 30

	chatPanelWidth, chatWidth, sidebarWidth := model.layoutDimensions()

	if sidebarWidth <= 0 {
		t.Fatalf("expected sidebar width to be enabled, got %d", sidebarWidth)
	}
	if chatPanelWidth+sidebarWidth+sidebarGapWidth != 140 {
		t.Fatalf("expected panel widths to fit viewport, got chat=%d sidebar=%d", chatPanelWidth, sidebarWidth)
	}
	if chatWidth != chatPanelWidth-2 {
		t.Fatalf("expected chat content width to account for panel padding, got %d", chatWidth)
	}
}

func TestWhenViewportIsNarrowItShouldUseSingleColumnLayout(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 60
	model.height = 24

	chatPanelWidth, chatWidth, sidebarWidth := model.layoutDimensions()

	if sidebarWidth != 0 {
		t.Fatalf("expected sidebar to be disabled when width < 80, got %d", sidebarWidth)
	}
	if chatPanelWidth != 60 {
		t.Fatalf("expected chat panel to consume full width, got %d", chatPanelWidth)
	}
	if chatWidth != 58 {
		t.Fatalf("expected chat content width to be 58, got %d", chatWidth)
	}
}

func TestWhenSidebarIsRenderedItShouldIncludeOperationalSections(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24
	model.totalTokens = 1450
	model.lastEvent = "Running tool"
	model.activeTool = "read_file"

	model.appendMessage(MessageSystem, "Session started")
	model.activeTools["tool-1"] = toolRunState{
		ToolName:  "read_file",
		StartedAt: model.messages[0].Timestamp,
	}

	sidebar := model.renderSidebar(34, 32)
	plain := ansi.Strip(sidebar)

	for _, expected := range []string{"SESSION", "RUNTIME", "TASKS", "CHANGES", "TOOLS", "AGENTS", "KEYS"} {
		if !strings.Contains(plain, expected) {
			t.Fatalf("expected sidebar to contain %q, got %q", expected, plain)
		}
	}
}

func TestWhenSidebarFocusCyclesItShouldMoveAcrossSections(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24
	model.workspaceExpanded = true

	if got := model.sidebarFocusedSectionID(); got != sidebarSectionAgents {
		t.Fatalf("expected initial focus on agents (workspace-first), got %q", got)
	}

	// Tab toggles workspace expand/collapse (PR3.3); left/right fold sections
	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyLeft}))
	model.setSidebarFocusBySectionID(sidebarSectionTasks)
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionTasks {
		t.Fatalf("expected focus on tasks after setFocus, got %q", got)
	}

	model.setSidebarFocusBySectionID(sidebarSectionAgents)
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionAgents {
		t.Fatalf("expected focus back on agents, got %q", got)
	}
}

func TestWhenSidebarSectionIsCollapsedItShouldHideSectionBody(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24
	model.setSidebarFocusBySectionID(sidebarSectionSession)

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyLeft}))
	sidebar := model.renderSidebar(34, 20)
	plain := ansi.Strip(sidebar)

	if !strings.Contains(plain, "❯ ▶ SESSION") {
		t.Fatalf("expected collapsed session section marker, got %q", plain)
	}
	if strings.Contains(plain, "app: Codegentic") {
		t.Fatalf("expected session body to be hidden when collapsed, got %q", plain)
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyRight}))
	sidebar = model.renderSidebar(34, 20)
	plain = ansi.Strip(sidebar)
	if !strings.Contains(plain, "❯ ▼ SESSION") {
		t.Fatalf("expected expanded session section marker, got %q", plain)
	}
	if !strings.Contains(plain, "app: Codegentic") {
		t.Fatalf("expected session body to be visible when expanded, got %q", plain)
	}
}

func TestWhenShortcutsOverlayIsRenderedItShouldContainLegendAndCloseHint(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 120
	model.height = 28

	overlay := model.renderShortcutsOverlay(model.width, model.height, true)
	plain := ansi.Strip(overlay)

	if !strings.Contains(plain, "KEYBOARD SHORTCUTS") {
		t.Fatalf("expected keyboard shortcuts title, got %q", plain)
	}
	if !strings.Contains(plain, "Press ? or Esc to close") {
		t.Fatalf("expected close hint, got %q", plain)
	}
	if !strings.Contains(plain, "Tab/Shift+Tab") {
		t.Fatalf("expected sidebar shortcuts in overlay, got %q", plain)
	}
}

func TestWhenSidebarHeaderRowsAreRequestedItShouldMapToExpectedSectionOrder(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})

	agentsRow, ok := model.sidebarHeaderRow(sidebarSectionAgents)
	if !ok || agentsRow != 0 {
		t.Fatalf("expected agents header at row 0 (workspace-first), got row=%d ok=%t", agentsRow, ok)
	}

	sessionRow, ok := model.sidebarHeaderRow(sidebarSectionSession)
	if !ok || sessionRow < 4 {
		t.Fatalf("expected session header after workspace cards, got row=%d ok=%t", sessionRow, ok)
	}

	runtimeRow, ok := model.sidebarHeaderRow(sidebarSectionRuntime)
	if !ok || runtimeRow <= sessionRow {
		t.Fatalf("expected runtime header after session, got row=%d ok=%t", runtimeRow, ok)
	}

	toolsRow, ok := model.sidebarHeaderRow(sidebarSectionTools)
	if !ok || toolsRow <= runtimeRow {
		t.Fatalf("expected tools header after runtime, got row=%d ok=%t", toolsRow, ok)
	}

	keysRow, ok := model.sidebarHeaderRow(sidebarSectionKeys)
	if !ok || keysRow <= toolsRow {
		t.Fatalf("expected keys header after tools, got row=%d ok=%t", keysRow, ok)
	}
}

func TestWhenIdleWorkspaceShowsEmptyPanelsWithCounts(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 140
	model.height = 24

	sidebar := model.renderSidebar(34, 32)
	plain := ansi.Strip(sidebar)

	for _, s := range []string{"AGENTS (3)", "TASKS (0)", "CHANGES (0)"} {
		if !strings.Contains(plain, s) {
			t.Fatalf("expected %q in workspace, got %q", s, plain)
		}
	}
	if !strings.Contains(plain, "No tasks yet") || !strings.Contains(plain, "No changes yet") {
		t.Fatalf("expected No tasks yet / No changes yet in empty sections, got %q", plain)
	}
}

func TestWhenNarrowTerminalShowsCollapsedWorkspace(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 80
	model.height = 24

	_, _, sidebarWidth := model.layoutDimensions()
	if sidebarWidth != miniWorkspaceWidth {
		t.Fatalf("expected narrow workspace strip width %d, got %d", miniWorkspaceWidth, sidebarWidth)
	}

	strip := model.renderMiniWorkspaceCards(sidebarWidth, model.chatHeight())
	plain := ansi.Strip(strip)

	if !strings.Contains(plain, "AGENTS") || !strings.Contains(plain, "TASKS") || !strings.Contains(plain, "CHANGES") {
		t.Fatalf("expected AGENTS/TASKS/CHANGES mini-cards, got %q", plain)
	}
	if !strings.Contains(plain, "No tasks yet") || !strings.Contains(plain, "No changes yet") {
		t.Fatalf("expected empty state copy in mini-cards, got %q", plain)
	}
}

func TestWhenIdleChatShowsEmptyStateBlock(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 120
	model.height = 24

	_, chatWidth, _ := model.layoutDimensions()
	chat := model.renderChat(chatWidth)
	plain := ansi.Strip(chat)

	if !strings.Contains(plain, "What do you want to do?") {
		t.Fatalf("expected empty-state title, got %q", plain)
	}
	if !strings.Contains(plain, "shortcuts") {
		t.Fatalf("expected shortcuts hint in empty state, got %q", plain)
	}
	if !strings.Contains(plain, "Review a change") {
		t.Fatalf("expected suggestion in empty state, got %q", plain)
	}
}

func TestWhenHeaderHasLongModelNameItShouldTruncateCleanly(t *testing.T) {
	theme := styles.NewTheme()
	longModel := "very-long-model-name-that-exceeds-typical-width"
	rendered := components.RenderHeader(
		"Codegentic",
		longModel,
		"default-session",
		"openai",
		"idle",
		"",
		"Ready",
		0,
		140,
		false,
		0,
		theme,
	)
	plain := ansi.Strip(rendered)
	if strings.Contains(plain, longModel) {
		t.Fatalf("expected long model name to be truncated, got full name in %q", plain)
	}
	if !strings.Contains(plain, "...") {
		t.Fatalf("expected ellipsis in truncated model, got %q", plain)
	}
}

func TestWhenSessionHasOnlySystemMessage_EmptyStateStillShows(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 120
	model.height = 24
	model.Update(initMsg{})

	_, chatWidth, _ := model.layoutDimensions()
	chat := model.renderChat(chatWidth)
	plain := ansi.Strip(chat)

	if !strings.Contains(plain, "What do you want to do?") {
		t.Fatalf("expected empty-state block with only system message, got %q", plain)
	}
	if !strings.Contains(plain, "Review a change") {
		t.Fatalf("expected suggestions in empty state, got %q", plain)
	}
}

func TestWhenWidthIsNarrow_ShowsMiniCardsNotSingleWorkspaceBox(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 90
	model.height = 24
	model.workspaceExpanded = false

	_, _, sidebarWidth := model.layoutDimensions()
	if sidebarWidth != miniWorkspaceWidth {
		t.Fatalf("expected mini-cards width %d at 90 cols, got %d", miniWorkspaceWidth, sidebarWidth)
	}

	content := model.renderMiniWorkspaceCards(sidebarWidth, model.chatHeight())
	plain := ansi.Strip(content)

	if strings.Contains(plain, "WORKSPACE") && strings.Contains(plain, "AGENTS:3") && strings.Contains(plain, "TASKS:0") {
		t.Fatalf("expected mini-cards format, not single WORKSPACE box, got %q", plain)
	}
	if !strings.Contains(plain, "AGENTS") || !strings.Contains(plain, "TASKS") || !strings.Contains(plain, "CHANGES") {
		t.Fatalf("expected AGENTS/TASKS/CHANGES structure, got %q", plain)
	}
}

func TestWorkspaceToggle_TabExpandsAndCollapses(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 100
	model.height = 24

	model.workspaceExpanded = false
	_, _, w1 := model.layoutDimensions()
	if w1 != miniWorkspaceWidth {
		t.Fatalf("expected mini-cards when collapsed, got width %d", w1)
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	if !model.workspaceExpanded {
		t.Fatalf("expected Tab to expand workspace")
	}
	_, _, w2 := model.layoutDimensions()
	if w2 == miniWorkspaceWidth {
		t.Fatalf("expected full sidebar when expanded at 100 cols, got mini width")
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	if model.workspaceExpanded {
		t.Fatalf("expected second Tab to collapse workspace")
	}
	_, _, w3 := model.layoutDimensions()
	if w3 != miniWorkspaceWidth {
		t.Fatalf("expected mini-cards after collapse, got width %d", w3)
	}
}

func TestWhenIdleAt96ColsShowsFullRedesign(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1, SnapshotMode: true})
	model.width = 96
	model.height = 24
	model.workspaceExpanded = true

	_, chatWidth, sidebarWidth := model.layoutDimensions()
	if sidebarWidth <= 0 {
		t.Fatalf("expected sidebar at 96 cols, got %d", sidebarWidth)
	}
	if sidebarWidth == miniWorkspaceWidth {
		t.Fatalf("expected full sidebar when expanded at 96 cols, got mini width")
	}

	chat := model.renderChat(chatWidth)
	plainChat := ansi.Strip(chat)
	if !strings.Contains(plainChat, "What do you want to do?") {
		t.Fatalf("expected empty-state block at 96 cols, got %q", plainChat)
	}

	sidebar := model.renderSidebar(sidebarWidth, model.chatHeight())
	plainSidebar := ansi.Strip(sidebar)
	if !strings.Contains(plainSidebar, "AGENTS") || !strings.Contains(plainSidebar, "SESSION") {
		t.Fatalf("expected full workspace cards at 96 cols, got %q", plainSidebar)
	}
}

func TestWhenSidebarRowPointsToBodyItShouldNotResolveASectionHeader(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})

	if id, ok := model.sidebarSectionIDAtRow(1); ok {
		t.Fatalf("expected body row to not resolve section header, got %q", id)
	}
	if id, ok := model.sidebarSectionIDAtRow(-1); ok {
		t.Fatalf("expected negative row to not resolve section header, got %q", id)
	}
}
