package components

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

// RenderInput draws the one-line prompt/input area. When inputFocused is false (e.g. approval pending),
// the input uses a secondary style without the focus border.
func RenderInput(input string, indicator string, streaming bool, width int, inputFocused bool, theme styles.Theme) string {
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
		text := textStyle.Render(textValue)
		line = lipgloss.JoinHorizontal(lipgloss.Top, sp, prompt, sp, cursor, sp, text)
	} else {
		text := textStyle.Render(textValue)
		line = lipgloss.JoinHorizontal(lipgloss.Top, sp, prompt, sp, text, cursor)
	}
	container := theme.Input
	if inputFocused {
		container = theme.InputFocused
	}
	return container.Width(width).MaxWidth(width).Render(line)
}
