package styles

import "github.com/charmbracelet/lipgloss"

// Theme holds all visual styles for the TUI.
type Theme struct {
	// Layout
	Canvas               lipgloss.Style
	Panel                lipgloss.Style
	Header               lipgloss.Style
	HeaderApp            lipgloss.Style
	HeaderMeta           lipgloss.Style
	HeaderStatusIdle     lipgloss.Style
	HeaderStatusThinking lipgloss.Style
	HeaderStatusRunning  lipgloss.Style
	HeaderStatusError    lipgloss.Style
	ChatArea             lipgloss.Style
	Input                lipgloss.Style
	InputFocused         lipgloss.Style
	InputPlaceholder     lipgloss.Style
	Help                 lipgloss.Style

	// Workspace and review (PR3)
	WorkspaceCard      lipgloss.Style
	WorkspaceCardTitle lipgloss.Style
	ReviewPanel        lipgloss.Style
	ReviewPanelTitle   lipgloss.Style
	FocusBorder        lipgloss.Style
	ChatDimmed         lipgloss.Style

	// Messages
	User        lipgloss.Style
	Assistant   lipgloss.Style
	ToolCall    lipgloss.Style
	System      lipgloss.Style
	ToolSuccess lipgloss.Style
	ToolWarning lipgloss.Style
	ToolError   lipgloss.Style

	// Message labels/icons
	UserLabel      lipgloss.Style
	AssistantLabel lipgloss.Style
	ToolLabel      lipgloss.Style
	SystemLabel    lipgloss.Style
	PanelLabel     lipgloss.Style

	// Left borders for messages
	UserBorder      lipgloss.Style
	AssistantBorder lipgloss.Style
}

// NewTheme returns a minimal default theme.
func NewTheme() Theme {
	base := lipgloss.Color("0") // ANSI black keeps compatibility in low-color terminals.
	elevated := lipgloss.Color("#121A26")
	primary := lipgloss.Color("#66B7FF")
	secondary := lipgloss.Color("#75D09A")
	accent := lipgloss.Color("#FFCB6B")
	success := lipgloss.Color("#7EE787")
	warning := lipgloss.Color("#FFCB6B")
	errColor := lipgloss.Color("#FF8E8E")
	text := lipgloss.Color("#EAF2FF")
	textMuted := lipgloss.Color("#9AB0C7")
	border := lipgloss.Color("#2D425E")
	headerBorder := lipgloss.Color("#35517A")
	panelBorder := lipgloss.Color("#2E486D")

	canvas := lipgloss.NewStyle().Background(base).Foreground(text)
	panel := lipgloss.NewStyle().Background(elevated).Foreground(text)

	return Theme{
		Canvas: canvas,
		Panel:  panel,
		Header: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text).
			Padding(0, 1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderBottomForeground(headerBorder),
		HeaderApp: lipgloss.NewStyle().
			Inherit(canvas).
			Bold(true).
			Foreground(primary).
			Padding(0, 1),
		HeaderMeta: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted),
		HeaderStatusIdle: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(textMuted).
			Background(elevated).
			Padding(0, 1).
			Bold(true),
		HeaderStatusThinking: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(accent).
			Background(elevated).
			Padding(0, 1).
			Bold(true),
		HeaderStatusRunning: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(primary).
			Background(elevated).
			Padding(0, 1).
			Bold(true),
		HeaderStatusError: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(errColor).
			Background(elevated).
			Padding(0, 1).
			Bold(true),
		ChatArea: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text).
			Padding(0, 1),
		Input: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text),
		InputFocused: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text).
			BorderStyle(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderLeft(true).
			BorderBottom(true).
			BorderRight(true).
			BorderForeground(border).
			BorderTopForeground(border).
			Padding(0, 1),
		InputPlaceholder: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted),
		Help: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted).
			Padding(0, 1).
			Faint(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderTopForeground(border),
		WorkspaceCard: lipgloss.NewStyle().
			Inherit(panel).
			Padding(0, 1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderLeft(true).
			BorderBottom(true).
			BorderRight(true).
			BorderForeground(panelBorder),
		WorkspaceCardTitle: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(text).
			Bold(true).
			Underline(true),
		ReviewPanel: lipgloss.NewStyle().
			Inherit(panel).
			Padding(0, 1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderTop(true).
			BorderLeft(true).
			BorderBottom(true).
			BorderRight(true).
			BorderForeground(warning),
		ReviewPanelTitle: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(warning).
			Bold(true),
		FocusBorder: lipgloss.NewStyle().
			BorderForeground(primary),
		ChatDimmed: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted),
		User: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text),
		Assistant: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(text),
		ToolCall: lipgloss.NewStyle().
			Inherit(panel).
			Padding(0, 1).
			BorderStyle(lipgloss.NormalBorder()).
			BorderLeft(true).
			BorderForeground(panelBorder),
		System: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted).
			Italic(true),
		ToolSuccess: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(success),
		ToolWarning: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(warning),
		ToolError: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(errColor),
		UserLabel: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(primary).
			Bold(true),
		AssistantLabel: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(secondary).
			Bold(true),
		ToolLabel: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(accent).
			Bold(true),
		SystemLabel: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(textMuted).
			Italic(true).
			Faint(true),
		PanelLabel: lipgloss.NewStyle().
			Inherit(panel).
			Foreground(textMuted).
			Italic(true).
			Faint(true),
		UserBorder: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(primary).
			Bold(true),
		AssistantBorder: lipgloss.NewStyle().
			Inherit(canvas).
			Foreground(secondary).
			Bold(true),
	}
}
