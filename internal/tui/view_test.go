package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	model.width = 96
	model.height = 24

	chatPanelWidth, chatWidth, sidebarWidth := model.layoutDimensions()

	if sidebarWidth != 0 {
		t.Fatalf("expected sidebar to be disabled, got %d", sidebarWidth)
	}
	if chatPanelWidth != 96 {
		t.Fatalf("expected chat panel to consume full width, got %d", chatPanelWidth)
	}
	if chatWidth != 94 {
		t.Fatalf("expected chat content width to be 94, got %d", chatWidth)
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

	sidebar := model.renderSidebar(34, 20)
	plain := ansi.Strip(sidebar)

	for _, expected := range []string{"SESSION", "RUNTIME", "TOOLS", "KEYS"} {
		if !strings.Contains(plain, expected) {
			t.Fatalf("expected sidebar to contain %q, got %q", expected, plain)
		}
	}
}

func TestWhenSidebarFocusCyclesItShouldMoveAcrossSections(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24

	if got := model.sidebarFocusedSectionID(); got != sidebarSectionSession {
		t.Fatalf("expected initial focus on session, got %q", got)
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionRuntime {
		t.Fatalf("expected focus on runtime after tab, got %q", got)
	}

	model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab, Mod: tea.ModShift}))
	if got := model.sidebarFocusedSectionID(); got != sidebarSectionSession {
		t.Fatalf("expected focus on session after shift+tab, got %q", got)
	}
}

func TestWhenSidebarSectionIsCollapsedItShouldHideSectionBody(t *testing.T) {
	model := NewModel(Options{RandomSeed: 1})
	model.width = 140
	model.height = 24
	model.sidebarFocus = 0 // session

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

	sessionRow, ok := model.sidebarHeaderRow(sidebarSectionSession)
	if !ok || sessionRow != 0 {
		t.Fatalf("expected session header at row 0, got row=%d ok=%t", sessionRow, ok)
	}

	runtimeRow, ok := model.sidebarHeaderRow(sidebarSectionRuntime)
	if !ok || runtimeRow != 5 {
		t.Fatalf("expected runtime header at row 5, got row=%d ok=%t", runtimeRow, ok)
	}

	toolsRow, ok := model.sidebarHeaderRow(sidebarSectionTools)
	if !ok || toolsRow != 11 {
		t.Fatalf("expected tools header at row 11, got row=%d ok=%t", toolsRow, ok)
	}

	keysRow, ok := model.sidebarHeaderRow(sidebarSectionKeys)
	if !ok || keysRow != 14 {
		t.Fatalf("expected keys header at row 14, got row=%d ok=%t", keysRow, ok)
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
