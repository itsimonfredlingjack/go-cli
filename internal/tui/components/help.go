package components

import "github.com/codegentic/codegentic/internal/tui/styles"

// RenderHelp draws the one-line shortcuts hint. When workspaceCompact is true
// (sidebar shows mini-cards), the hint is "Tab: expand workspace"; otherwise "Tab: collapse workspace".
func RenderHelp(width int, sidebarActive bool, workspaceCompact bool, overlayOpen bool, theme styles.Theme) string {
	if overlayOpen {
		line := "Shortcuts overlay open · Press ? or Esc to close"
		if width < 52 {
			line = "? or Esc to close"
		}
		return theme.Help.Width(width).MaxWidth(width).Render(line)
	}

	line := "Enter send · PgUp/PgDn scroll · Esc cancel stream · Ctrl+C quit"
	if sidebarActive {
		if workspaceCompact {
			line = "Enter send · PgUp/PgDn scroll · Esc cancel stream · Tab: expand workspace · ? shortcuts · Ctrl+C quit"
		} else {
			line = "Enter send · PgUp/PgDn scroll · Esc cancel stream · Tab: collapse · ←/→ fold · ? shortcuts · Ctrl+C quit"
		}
	} else {
		line = "Enter send · PgUp/PgDn scroll · Esc cancel stream · ? shortcuts · Ctrl+C quit"
	}
	if width < 64 {
		line = "Enter send · Esc cancel · ? shortcuts · Ctrl+C quit"
		if sidebarActive {
			if workspaceCompact {
				line = "Enter send · Esc cancel · Tab expand · ? shortcuts · Ctrl+C quit"
			} else {
				line = "Enter send · Esc cancel · Tab collapse · ←/→ fold · ? shortcuts · Ctrl+C quit"
			}
		}
	}
	if width < 44 {
		line = "Enter · Esc · ? · Ctrl+C"
		if sidebarActive {
			line = "Enter · Esc · Tab · ?"
		}
	}
	return theme.Help.Width(width).MaxWidth(width).Render(line)
}
