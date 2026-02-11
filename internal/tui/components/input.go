package components

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

// RenderInput draws the one-line prompt/input area.
func RenderInput(input string, indicator string, streaming bool, width int, theme styles.Theme) string {
	sp := theme.Canvas.Render(" ")
	prompt := theme.UserLabel.Render("YOU " + indicator + " »")
	textValue := input
	textStyle := theme.Input
	switch {
	case streaming:
		textValue = "Streaming... Busy, press Esc to cancel"
		if width < 56 {
			textValue = "Streaming... Esc to cancel"
		}
		textStyle = theme.User
	case strings.TrimSpace(input) == "":
		textValue = "Describe a change, review request, or debugging task..."
		if width < 56 {
			textValue = "Describe a task..."
		}
		textStyle = theme.InputPlaceholder
	default:
		textStyle = theme.User
	}
	cursor := ""
	if !streaming {
		cursor = theme.UserLabel.Render("▎")
	}
	var line string
	if !streaming && strings.TrimSpace(input) == "" {
		// Empty: prompt + cursor, then placeholder after
		text := textStyle.Render(textValue)
		line = lipgloss.JoinHorizontal(lipgloss.Top, sp, prompt, sp, cursor, sp, text)
	} else {
		text := textStyle.Render(textValue)
		line = lipgloss.JoinHorizontal(lipgloss.Top, sp, prompt, sp, text, cursor)
	}
	return theme.InputFocused.Width(width).MaxWidth(width).Render(line)
}
