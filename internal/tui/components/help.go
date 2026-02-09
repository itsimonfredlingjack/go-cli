package components

import "github.com/codegentic/codegentic/internal/tui/styles"

// RenderHelp draws the one-line shortcuts hint.
func RenderHelp(width int, sidebarActive bool, overlayOpen bool, theme styles.Theme) string {
	if overlayOpen {
		line := "Shortcuts overlay open · Press ? or Esc to close"
		if width < 52 {
			line = "? or Esc to close"
		}
		return theme.Help.Width(width).MaxWidth(width).Render(line)
	}

	line := "Enter send · PgUp/PgDn scroll · Esc cancel stream · Ctrl+C quit"
	if sidebarActive {
		line = "Enter send · PgUp/PgDn scroll · Esc cancel stream · Tab panel · ←/→ fold · ? shortcuts · Ctrl+C quit"
	} else {
		line = "Enter send · PgUp/PgDn scroll · Esc cancel stream · ? shortcuts · Ctrl+C quit"
	}
	if width < 64 {
		line = "Enter send · Esc cancel · ? shortcuts · Ctrl+C quit"
		if sidebarActive {
			line = "Enter send · Esc cancel · Tab panel · ←/→ fold · ? shortcuts · Ctrl+C quit"
		}
	}
	if width < 44 {
		line = "Enter · Esc · ? · Ctrl+C"
		if sidebarActive {
			line = "Enter · Esc · Tab · ←/→ · ?"
		}
	}
	return theme.Help.Width(width).MaxWidth(width).Render(line)
}
