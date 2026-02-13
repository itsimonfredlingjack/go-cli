package components

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

const (
	HeaderMaxProviderLen = 14
	HeaderMaxModelLen    = 16
)

// RenderHeader builds a two-line header: Line 1 = brand + state chip; Line 2 = compact uppercase chips (MODE PROVIDER MODEL SKILLS AUTO TOKENS).
func RenderHeader(appName, modelName, sessionName, providerName, state, activeTool, event string, tokenTotal int, width int, autoApprove bool, skillCount int, theme styles.Theme) string {
	if state == "" {
		state = "idle"
	}

	// Line 1: Brand + state chip only
	stateLabel := headerStateLabel(state)
	stateChip := statusStyle(state, theme).Render(stateLabel)
	app := theme.HeaderApp.Render(appName)
	line1 := lipgloss.JoinHorizontal(lipgloss.Top, app, theme.Canvas.Render("  "), stateChip)
	line1 = theme.Header.Width(width).MaxWidth(width).Render(TruncateLine(line1, width))

	// Line 2: MODE mock PROVIDER mock MODEL placeholder… SKILLS 0 AUTO off TOKENS 0 (uppercase labels, hard truncation)
	line2Parts := line2Chips(providerName, modelName, skillCount, autoApprove, tokenTotal, state)
	line2 := theme.HeaderMeta.Render(strings.Join(line2Parts, " "))
	line2 = theme.Header.Width(width).MaxWidth(width).Render(TruncateLine(line2, width))

	return lipgloss.JoinVertical(lipgloss.Left, line1, line2)
}

func truncateStr(s string, maxLen int) string {
	if maxLen <= 0 || utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:max(0, maxLen-3)]) + "..."
}

func line2Chips(providerName, modelName string, skillCount int, autoApprove bool, tokenTotal int, state string) []string {
	mode := providerName
	if strings.ToLower(strings.TrimSpace(providerName)) == "mock" {
		mode = "mock"
	}
	provider := truncateStr(providerName, HeaderMaxProviderLen)
	model := truncateStr(modelName, HeaderMaxModelLen)

	parts := []string{
		"MODE", mode,
		"PROVIDER", provider,
		"MODEL", model,
		"SKILLS", fmt.Sprintf("%d", skillCount),
		"AUTO",
	}
	if autoApprove {
		parts = append(parts, "on")
	} else {
		parts = append(parts, "off")
	}
	parts = append(parts, "TOKENS", formatTokenCount(tokenTotal))
	if state == "thinking" || state == "tool-running" {
		parts = append(parts, "·", "Esc cancel")
	}
	if state == "awaiting-approval" {
		parts = append(parts, "·", "y/n")
	}
	return parts
}

func headerStateLabel(state string) string {
	switch state {
	case "thinking", "tool-running":
		return "[RUNNING]"
	case "awaiting-approval":
		return "[WAITING APPROVAL]"
	case "error":
		return "[ERROR]"
	default:
		return "[IDLE]"
	}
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
	case "awaiting-approval":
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
