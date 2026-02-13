package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/agent"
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

	// PR3: always-on workspace; PR3.3: full sidebar at 96+
	workspaceMinWidth         = 80
	fullWorkspaceMinWidth     = 96
	narrowWorkspaceStripWidth = 24
	miniWorkspaceWidth        = 26 // compact mini-cards (80-26-1=53 >= chatMinPanelWidth)

	// PR3.2: consistent spacing (snap to grid)
	sectionPaddingH = 1 // horizontal padding for sections
	chatPaddingH    = 1 // chat area horizontal padding (matches ChatArea style)
	cardPaddingH    = 1 // card/panel horizontal padding

	sidebarSectionSession = "session"
	sidebarSectionRuntime = "runtime"
	sidebarSectionTasks   = "tasks"
	sidebarSectionChanges = "changes"
	sidebarSectionTools   = "tools"
	sidebarSectionAgents  = "agents"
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
		m.providerName,
		string(m.agentState),
		m.activeTool,
		m.lastEvent,
		m.totalTokens,
		m.width,
		m.autoApprove,
		m.skillCount,
		m.theme,
	)

	chatContent := m.renderChat(chatWidth)
	if m.pendingApproval != nil {
		chatContent = m.theme.ChatDimmed.Render(chatContent)
	}
	chat := m.theme.ChatArea.Width(chatPanelWidth).MaxWidth(chatPanelWidth).Render(chatContent)
	mainArea := chat
	if sidebarWidth > 0 {
		var sidebar string
		if sidebarWidth == miniWorkspaceWidth {
			sidebar = m.renderMiniWorkspaceCards(sidebarWidth, m.chatHeight())
		} else {
			sidebar = m.renderSidebar(sidebarWidth, m.chatHeight())
		}
		dividerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#2E486D"))
		dividerLines := make([]string, m.chatHeight())
		for i := range dividerLines {
			dividerLines[i] = dividerStyle.Render("\u2502")
		}
		divider := strings.Join(dividerLines, "\n")
		mainArea = lipgloss.JoinHorizontal(lipgloss.Top, chat, divider, sidebar)
	}

	parts := []string{header, mainArea}

	if m.pendingApproval != nil && m.pendingApproval.preview != nil {
		parts = append(parts, m.renderReviewApprovePanel(chatPanelWidth))
	}

	inputFocused := m.pendingApproval == nil
	input := components.RenderInput(string(m.inputRunes), m.currentInputIndicator(), m.streaming, m.width, inputFocused, m.theme)
	help := components.RenderHelp(m.width, sidebarWidth > 0, m.isWorkspaceCompact(), m.showShortcuts, m.theme)
	parts = append(parts, input, help)

	out := strings.Join(parts, "\n")
	if m.showShortcuts {
		out = m.renderShortcutsOverlay(m.width, m.height, sidebarWidth > 0)
	}
	view := tea.NewView(out)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

const (
	emptyStateTitle       = "What do you want to do?"
	emptyStateHint        = "? shortcuts"
	emptyStateSuggestions = "Review a change · Implement a fix · Explain an error · Search the repo (grep)"
)

func hasUserOrAssistantContent(messages []Message) bool {
	for _, msg := range messages {
		if msg.Kind == MessageUser || msg.Kind == MessageAssistant {
			return true
		}
	}
	return false
}

func (m *Model) renderChat(width int) string {
	lines := m.chatLines(width)
	height := m.chatHeight()

	if !hasUserOrAssistantContent(m.messages) {
		return m.renderEmptyChatState(width, height)
	}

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

func (m *Model) renderEmptyChatState(width int, height int) string {
	title := m.theme.UserLabel.Render(emptyStateTitle)
	suggestions := m.theme.ChatDimmed.Render(components.TruncateLine(emptyStateSuggestions, width))
	hint := m.theme.InputPlaceholder.Render(emptyStateHint)

	block := []string{"", title, "", suggestions, "", hint}
	lines := make([]string, 0, height)
	lines = append(lines, block...)
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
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

	if m.width < workspaceMinWidth {
		return
	}

	// PR3.3: workspaceExpanded + breakpoints. 80-95: mini-cards or compressed full; 96+: full or mini.
	if m.workspaceExpanded {
		// Full sidebar: 96+ uses normal width; 80-95 uses compressed
		sw := sidebarPreferredWidth
		if m.width < fullWorkspaceMinWidth {
			sw = miniWorkspaceWidth - 2 // 26 cols to fit at width 80
		}
		chatPanelWidth = m.width - sw - sidebarGapWidth
		if chatPanelWidth >= chatMinPanelWidth {
			sidebarWidth = sw
			chatWidth = max(1, chatPanelWidth-2)
		} else {
			// Not enough room for full; fall back to mini-cards
			sw = miniWorkspaceWidth
			chatPanelWidth = m.width - sw - sidebarGapWidth
			if chatPanelWidth >= chatMinPanelWidth {
				sidebarWidth = sw
				chatWidth = max(1, chatPanelWidth-2)
			}
		}
		return
	}

	// Compact: mini-cards
	sw := miniWorkspaceWidth
	chatPanelWidth = m.width - sw - sidebarGapWidth
	if chatPanelWidth < chatMinPanelWidth {
		chatPanelWidth = max(1, m.width)
		chatWidth = max(1, chatPanelWidth-2)
		sidebarWidth = 0
		return
	}
	sidebarWidth = sw
	chatWidth = max(1, chatPanelWidth-2)
	return
}

func (m *Model) isWorkspaceCompact() bool {
	_, _, w := m.layoutDimensions()
	return w == miniWorkspaceWidth
}

func (m *Model) isWorkspaceFull() bool {
	_, _, w := m.layoutDimensions()
	return w > miniWorkspaceWidth
}

func (m *Model) renderMiniWorkspaceCards(width int, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	contentWidth := max(1, width-4)

	agentLines := m.sidebarAgentLines()
	if len(agentLines) > 2 {
		agentLines = agentLines[:2]
	}
	taskLines := m.sidebarTaskLines()
	changeLines := m.sidebarChangedFilesLines()

	cards := []string{
		m.theme.WorkspaceCardTitle.Render(fmt.Sprintf("AGENTS (%d)", 3)),
		strings.Join(agentLines, "\n"),
		"",
		m.theme.WorkspaceCardTitle.Render(fmt.Sprintf("TASKS (%d)", len(m.workItems))),
		strings.Join(taskLines, "\n"),
		"",
		m.theme.WorkspaceCardTitle.Render(fmt.Sprintf("CHANGES (%d)", len(m.changedFiles))),
		strings.Join(changeLines, "\n"),
	}
	if m.pendingApproval != nil {
		cards = append(cards, "", "blocked")
	}

	body := strings.Join(cards, "\n")
	lines := strings.Split(body, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = components.TruncateLine(line, contentWidth)
	}
	return m.theme.WorkspaceCard.
		Width(width).
		MaxWidth(width).
		Render(strings.Join(lines, "\n"))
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
	// Workspace-first order: AGENTS, TASKS, CHANGES with counts, then SESSION/RUNTIME/TOOLS/KEYS
	return []sidebarSection{
		{
			ID:    sidebarSectionAgents,
			Title: fmt.Sprintf("AGENTS (%d)", 3), // always 3 roles
			Body:  m.sidebarAgentLines(),
		},
		{
			ID:    sidebarSectionTasks,
			Title: fmt.Sprintf("TASKS (%d)", len(m.workItems)),
			Body:  m.sidebarTaskLines(),
		},
		{
			ID:    sidebarSectionChanges,
			Title: fmt.Sprintf("CHANGES (%d)", len(m.changedFiles)),
			Body:  m.sidebarChangedFilesLines(),
		},
		{
			ID:    sidebarSectionSession,
			Title: "SESSION",
			Body: []string{
				fmt.Sprintf("app: %s", strings.TrimSpace(m.appName)),
				fmt.Sprintf("provider: %s", m.providerName),
				fmt.Sprintf("mode: %s", sessionModeLabel(m.providerName)),
				fmt.Sprintf("model: %s", strings.TrimSpace(m.modelName)),
				fmt.Sprintf("session: %s", strings.TrimSpace(m.sessionName)),
				fmt.Sprintf("auto-approve: %s", autoApproveLabel(m.autoApprove)),
				fmt.Sprintf("skills: %s", skillsLabel(m.skillCount)),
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

func sessionModeLabel(provider string) string {
	if strings.ToLower(strings.TrimSpace(provider)) == "mock" {
		return "mock"
	}
	return "real"
}

func autoApproveLabel(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func skillsLabel(count int) string {
	if count > 0 {
		return fmt.Sprintf("on (%d)", count)
	}
	return "off"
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

func (m *Model) sidebarTaskLines() []string {
	if len(m.workItems) == 0 {
		return []string{"No tasks yet"}
	}
	lines := make([]string, 0, len(m.workItems))
	for _, w := range m.workItems {
		frame := m.pulseFrame
		if m.snapshotMode {
			frame = 0
		}
		icon := taskStatusIcon(w.Status, frame)
		role := w.Role.DisplayName()
		hint := truncateStr(w.ArgsHint, ArgsHintMaxLen)
		if hint != "" {
			lines = append(lines, fmt.Sprintf("%s %s: %s %s", icon, role, w.ToolName, hint))
		} else {
			lines = append(lines, fmt.Sprintf("%s %s: %s", icon, role, w.ToolName))
		}
	}
	return lines
}

func taskStatusIcon(status string, pulseFrame int) string {
	switch status {
	case "running":
		spinner := []string{"\u22ee", "\u22ef", "\u22f0", "\u22f1"}
		return spinner[pulseFrame%len(spinner)]
	case "blocked":
		return "\u23f8" // pause
	case "done":
		return "\u2713" // check
	case "failed":
		return "\u2717" // x
	default:
		return "\u2022"
	}
}

func (m *Model) sidebarChangedFilesLines() []string {
	if len(m.changedFiles) == 0 {
		return []string{"No changes yet"}
	}
	lines := make([]string, 0, len(m.changedFiles))
	for _, c := range m.changedFiles {
		path := truncateStr(c.Path, PathMaxLen)
		lines = append(lines, fmt.Sprintf("%s (%s, %s)", path, c.Change, c.Role.DisplayName()))
	}
	return lines
}

func (m *Model) sidebarToolLines() []string {
	if len(m.activeTools) == 0 {
		return []string{"(empty)"}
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

func (m *Model) sidebarAgentLines() []string {
	roles := []agent.AgentRole{agent.RoleRepoScout, agent.RolePatchSmith, agent.RoleReviewer}
	lines := make([]string, 0, len(roles))
	if m.agentStatus == nil {
		m.agentStatus = defaultAgentStatus()
	}
	if m.agentLastAction == nil {
		m.agentLastAction = make(map[agent.AgentRole]string)
	}
	for _, r := range roles {
		state := m.agentStatus[r]
		if state == "" {
			state = agent.AgentStateIdle
		}
		last := m.agentLastAction[r]
		var icon string
		frame := m.pulseFrame
		if m.snapshotMode {
			frame = 0
		}
		switch state {
		case agent.AgentStateWorking:
			icon = taskStatusIcon("running", frame)
		case agent.AgentStateDone:
			icon = taskStatusIcon("done", 0)
		case agent.AgentStateWaitingApproval:
			icon = taskStatusIcon("blocked", 0)
		default:
			icon = ""
		}
		label := agentStateLabel(state)
		if last != "" {
			last = truncateStr(last, ArgsHintMaxLen)
			lines = append(lines, fmt.Sprintf("%s %s: %s", icon, r.DisplayName(), last))
		} else {
			lines = append(lines, fmt.Sprintf("%s %s: %s", icon, r.DisplayName(), label))
		}
	}
	return lines
}

func agentStateLabel(s agent.AgentState) string {
	switch s {
	case agent.AgentStateIdle:
		return "idle"
	case agent.AgentStateWorking:
		return "working"
	case agent.AgentStateWaitingApproval:
		return "waiting approval"
	case agent.AgentStateDone:
		return "done"
	default:
		return string(s)
	}
}

const reviewPanelMinLines = 8

func (m *Model) renderReviewApprovePanel(width int) string {
	if m.pendingApproval == nil || m.pendingApproval.preview == nil {
		return ""
	}
	p := m.pendingApproval.preview
	lines := []string{
		m.theme.ReviewPanelTitle.Render("REVIEW & APPROVE"),
		"",
		p.Path + ": " + p.Summary,
	}
	if p.ContentPreview != "" {
		for _, l := range strings.Split(p.ContentPreview, "\n") {
			lines = append(lines, truncateStr(l, PreviewMaxCharsPerLine))
		}
	}
	if p.OldSnippet != "" {
		lines = append(lines, "old: "+truncateStr(p.OldSnippet, PreviewMaxCharsPerLine))
	}
	if p.NewSnippet != "" {
		lines = append(lines, "new: "+truncateStr(p.NewSnippet, PreviewMaxCharsPerLine))
	}
	if len(lines) > PreviewMaxLines+4 {
		lines = lines[:PreviewMaxLines+4]
		lines = append(lines, "(truncated)")
	}
	for len(lines) < reviewPanelMinLines {
		lines = append(lines, "")
	}
	body := strings.Join(lines, "\n")
	panel := m.theme.ReviewPanel.Inherit(m.theme.FocusBorder)
	return panel.
		Width(max(1, width-2)).
		MaxWidth(max(1, width-2)).
		Render(components.TruncateLine(body, max(1, width-4)))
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
