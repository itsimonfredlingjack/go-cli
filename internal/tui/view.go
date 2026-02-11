package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/tui/components"
)

const (
	sidebarMinViewportWidth  = 118
	sidebarMinViewportHeight = 12
	sidebarPreferredWidth    = 34
	sidebarMinWidth          = 30
	sidebarMaxWidth          = 42
	sidebarGapWidth          = 1
	chatMinPanelWidth        = 52

	sidebarSectionSession = "session"
	sidebarSectionRuntime = "runtime"
	sidebarSectionTools   = "tools"
	sidebarSectionKeys    = "keys"
)

type sidebarSection struct {
	ID    string
	Title string
	Body  []string
}

// View renders the shell with adaptive zones:
// - narrow viewports: header, chat, input, help
// - wide viewports: header, chat + sidebar, input, help
func (m *Model) View() tea.View {
	chatPanelWidth, chatWidth, sidebarWidth := m.layoutDimensions()
	header := components.RenderHeader(
		m.appName,
		m.modelName,
		m.sessionName,
		string(m.agentState),
		m.activeTool,
		m.lastEvent,
		m.totalTokens,
		m.width,
		m.theme,
	)

	chat := m.theme.ChatArea.Width(chatPanelWidth).MaxWidth(chatPanelWidth).Render(m.renderChat(chatWidth))
	mainArea := chat
	if sidebarWidth > 0 {
		sidebar := m.renderSidebar(sidebarWidth, m.chatHeight())
		mainArea = lipgloss.JoinHorizontal(lipgloss.Top, chat, m.theme.Canvas.Render(strings.Repeat(" ", sidebarGapWidth)), sidebar)
	}

	input := components.RenderInput(string(m.inputRunes), m.currentInputIndicator(), m.streaming, m.width, m.theme)
	help := components.RenderHelp(m.width, sidebarWidth > 0, m.showShortcuts, m.theme)

	out := strings.Join([]string{header, mainArea, input, help}, "\n")
	if m.showShortcuts {
		out = m.renderShortcutsOverlay(m.width, m.height, sidebarWidth > 0)
	}
	view := tea.NewView(out)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

func (m *Model) renderChat(width int) string {
	lines := m.chatLines(width)
	height := m.chatHeight()

	start := m.chatScroll
	if start > len(lines) {
		start = len(lines)
	}
	end := start + height
	if end > len(lines) {
		end = len(lines)
	}

	visible := make([]string, 0, height)
	visible = append(visible, lines[start:end]...)
	for len(visible) < height {
		visible = append(visible, "")
	}

	for i, line := range visible {
		visible[i] = components.TruncateLine(line, width)
	}
	return strings.Join(visible, "\n")
}

func (m *Model) chatLines(width int) []string {
	if len(m.messages) == 0 {
		return []string{}
	}

	lines := make([]string, 0, len(m.messages)*2)
	for i, message := range m.messages {
		rendered := m.messageRenderer.Render(message, width)
		renderedLines := strings.Split(rendered, "\n")
		lines = append(lines, renderedLines...)
		if i < len(m.messages)-1 && message.Kind == MessageAssistant {
			lines = append(lines, "")
		}
	}

	return lines
}

func (m *Model) layoutDimensions() (chatPanelWidth int, chatWidth int, sidebarWidth int) {
	chatPanelWidth = max(1, m.width)
	chatWidth = max(1, chatPanelWidth-2)
	sidebarWidth = 0

	if m.width < sidebarMinViewportWidth || m.height < sidebarMinViewportHeight {
		return
	}

	sidebarWidth = sidebarPreferredWidth
	dynamic := m.width / 3
	if dynamic > sidebarWidth {
		sidebarWidth = dynamic
	}
	if sidebarWidth < sidebarMinWidth {
		sidebarWidth = sidebarMinWidth
	}
	if sidebarWidth > sidebarMaxWidth {
		sidebarWidth = sidebarMaxWidth
	}

	chatPanelWidth = m.width - sidebarWidth - sidebarGapWidth
	if chatPanelWidth < chatMinPanelWidth {
		chatPanelWidth = max(1, m.width)
		chatWidth = max(1, chatPanelWidth-2)
		sidebarWidth = 0
		return
	}

	chatWidth = max(1, chatPanelWidth-2)
	return
}

func (m *Model) renderSidebar(width int, height int) string {
	if width <= 0 {
		return ""
	}
	if height <= 0 {
		height = 1
	}

	contentWidth := max(1, width-4) // border + padding
	lines := m.sidebarLines()
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}

	for i, line := range lines {
		lines[i] = components.TruncateLine(line, contentWidth)
	}

	panel := m.theme.Panel.
		BorderStyle(lipgloss.NormalBorder()).
		BorderLeft(true).
		BorderForeground(lipgloss.Color("#2E486D")).
		Padding(0, 1)

	return panel.Width(width).MaxWidth(width).Render(strings.Join(lines, "\n"))
}

func (m *Model) sidebarLines() []string {
	lines := make([]string, 0, 24)
	focused := m.sidebarFocusedSectionID()
	hovered := strings.TrimSpace(m.sidebarHoverSectionID)
	appendSection := func(section sidebarSection) {
		if len(lines) > 0 {
			lines = append(lines, "")
		}

		collapsed := m.sidebarCollapsed[section.ID]
		marker := "▼"
		if collapsed {
			marker = "▶"
		}

		prefix := "  "
		titleStyle := m.theme.ToolLabel
		if focused == section.ID {
			prefix = "❯ "
			titleStyle = m.theme.UserLabel
		}
		if hovered == section.ID {
			titleStyle = titleStyle.Underline(true)
		}

		lines = append(lines, titleStyle.Render(prefix+marker+" "+section.Title))
		if collapsed {
			return
		}
		lines = append(lines, section.Body...)
	}

	for _, section := range m.sidebarSections() {
		appendSection(section)
	}

	return lines
}

func (m *Model) sidebarSections() []sidebarSection {
	event := strings.TrimSpace(m.lastEvent)
	if event == "" {
		event = "ready"
	}
	return []sidebarSection{
		{
			ID:    sidebarSectionSession,
			Title: "SESSION",
			Body: []string{
				fmt.Sprintf("app: %s", strings.TrimSpace(m.appName)),
				fmt.Sprintf("model: %s", strings.TrimSpace(m.modelName)),
				fmt.Sprintf("session: %s", strings.TrimSpace(m.sessionName)),
			},
		},
		{
			ID:    sidebarSectionRuntime,
			Title: "RUNTIME",
			Body: []string{
				fmt.Sprintf("state: %s", strings.ToUpper(string(m.agentState))),
				fmt.Sprintf("event: %s", event),
				fmt.Sprintf("tokens: %s", formatSidebarTokens(m.totalTokens)),
				fmt.Sprintf("scroll: %d/%d", m.chatScroll, m.maxScroll()),
			},
		},
		{
			ID:    sidebarSectionTools,
			Title: "TOOLS",
			Body:  m.sidebarToolLines(),
		},
		{
			ID:    sidebarSectionKeys,
			Title: "KEYS",
			Body: []string{
				"Enter send",
				"Esc cancel stream",
				"PgUp/PgDn scroll",
				"Ctrl+C quit",
			},
		},
	}
}

func (m *Model) sidebarSectionIDAtRow(row int) (string, bool) {
	if row < 0 {
		return "", false
	}

	currentRow := 0
	for index, section := range m.sidebarSections() {
		if index > 0 {
			currentRow++ // blank separator line
		}
		if currentRow == row {
			return section.ID, true
		}

		currentRow++ // header line
		if m.sidebarCollapsed[section.ID] {
			continue
		}
		currentRow += len(section.Body)
	}

	return "", false
}

func (m *Model) sidebarHeaderRow(sectionID string) (int, bool) {
	target := strings.TrimSpace(sectionID)
	if target == "" {
		return 0, false
	}

	currentRow := 0
	for index, section := range m.sidebarSections() {
		if index > 0 {
			currentRow++
		}
		if section.ID == target {
			return currentRow, true
		}

		currentRow++
		if m.sidebarCollapsed[section.ID] {
			continue
		}
		currentRow += len(section.Body)
	}

	return 0, false
}

func (m *Model) sidebarToolLines() []string {
	if len(m.activeTools) == 0 {
		return []string{"active: none"}
	}

	ids := make([]string, 0, len(m.activeTools))
	for id := range m.activeTools {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		tool := m.activeTools[id]
		name := strings.TrimSpace(tool.ToolName)
		if name == "" {
			name = "tool_call"
		}
		elapsed := time.Since(tool.StartedAt)
		lines = append(lines, fmt.Sprintf("%s (%s)", name, formatElapsed(elapsed)))
	}
	return lines
}

func formatSidebarTokens(count int) string {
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

func (m *Model) renderShortcutsOverlay(width, height int, sidebarActive bool) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}

	lines := []string{
		m.theme.UserLabel.Render("KEYBOARD SHORTCUTS"),
		"",
		"General",
		"  Enter    send message",
		"  Esc      cancel stream",
		"  PgUp/Dn  scroll chat",
		"  Ctrl+C   quit",
		"  ?        toggle this overlay",
	}
	if sidebarActive {
		lines = append(lines,
			"",
			"Sidebar (wide layout)",
			"  Tab/Shift+Tab  cycle section focus",
			"  \u2190 / \u2192        collapse / expand focused section",
		)
	}
	lines = append(lines, "", "Press ? or Esc to close")

	body := strings.Join(lines, "\n")
	panelWidth := width - 6
	if panelWidth > 84 {
		panelWidth = 84
	}
	if panelWidth < 34 {
		panelWidth = max(1, width-2)
	}

	overlay := m.theme.Panel.
		BorderStyle(lipgloss.DoubleBorder()).
		BorderForeground(lipgloss.Color("#66B7FF")).
		Padding(1, 2).
		Width(panelWidth).
		MaxWidth(panelWidth).
		Render(body)

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, overlay)
}
