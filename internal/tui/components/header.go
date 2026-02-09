package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

// RenderHeader builds the one-line top status.
func RenderHeader(appName, modelName, sessionName, state, activeTool, event string, tokenTotal int, width int, theme styles.Theme) string {
	if state == "" {
		state = "idle"
	}

	sp := theme.Canvas.Render(" ")
	stateChip := statusStyle(state, theme).Render(stateLabel(state, width))
	app := theme.HeaderApp.Render(appName)
	left := lipgloss.JoinHorizontal(lipgloss.Top, app, sp, stateChip)

	metaParts := metaPartsForWidth(state, activeTool, event, modelName, sessionName, tokenTotal, width)
	meta := theme.HeaderMeta.Render(strings.Join(metaParts, " · "))

	line := lipgloss.JoinHorizontal(lipgloss.Top, left, sp, theme.HeaderMeta.Render("·"), sp, meta)
	return theme.Header.Width(width).MaxWidth(width).Render(TruncateLine(line, width))
}

func stateLabel(state string, width int) string {
	upper := strings.ToUpper(strings.TrimSpace(state))
	if width >= 52 {
		return upper
	}

	switch state {
	case "thinking":
		return "THINK"
	case "tool-running":
		return "RUN"
	case "error":
		return "ERR"
	default:
		return "IDLE"
	}
}

func metaPartsForWidth(state, activeTool, event, modelName, sessionName string, tokenTotal, width int) []string {
	if width < 36 {
		return []string{fmt.Sprintf("tok:%s", formatTokenCount(tokenTotal))}
	}

	if width < 64 {
		parts := []string{
			fmt.Sprintf("tok:%s", formatTokenCount(tokenTotal)),
			fmt.Sprintf("m:%s", modelName),
		}
		if state == "thinking" || state == "tool-running" {
			parts = append([]string{"Esc cancel"}, parts...)
		}
		return parts
	}

	parts := make([]string, 0, 4)
	if state == "thinking" || state == "tool-running" {
		parts = append(parts, "Busy, press Esc to cancel")
	}
	if strings.TrimSpace(event) != "" {
		eventText := strings.TrimSpace(event)
		if activeTool != "" {
			eventText = fmt.Sprintf("%s (%s)", eventText, strings.TrimSpace(activeTool))
		}
		parts = append(parts, eventText)
	}
	parts = append(
		parts,
		fmt.Sprintf("model:%s", modelName),
		fmt.Sprintf("session:%s", sessionName),
		fmt.Sprintf("tokens %s", formatTokenCount(tokenTotal)),
	)
	return parts
}

func formatTokenCount(count int) string {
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

func statusStyle(state string, theme styles.Theme) lipgloss.Style {
	switch state {
	case "thinking":
		return theme.HeaderStatusThinking
	case "tool-running":
		return theme.HeaderStatusRunning
	case "error":
		return theme.HeaderStatusError
	default:
		return theme.HeaderStatusIdle
	}
}

// TruncateLine clips a line to fit width.
func TruncateLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Inline(true).Render(line)
}
