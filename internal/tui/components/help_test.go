package components

import (
	"strings"
	"testing"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

func TestWhenHelpRendersItShouldIncludePrimaryShortcutsOnly(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHelp(80, false, false, false, theme)

	if !strings.Contains(rendered, "Enter send") {
		t.Fatalf("expected Enter shortcut, got %q", rendered)
	}
	if !strings.Contains(rendered, "PgUp/PgDn scroll") {
		t.Fatalf("expected scroll shortcut, got %q", rendered)
	}
	if !strings.Contains(rendered, "Ctrl+C quit") {
		t.Fatalf("expected quit shortcut, got %q", rendered)
	}
	if !strings.Contains(rendered, "? shortcuts") {
		t.Fatalf("expected shortcut overlay hint, got %q", rendered)
	}
}

func TestWhenHelpRendersInNarrowWidthItShouldUseCompactShortcuts(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHelp(40, false, false, false, theme)

	if !strings.Contains(rendered, "Enter · Esc · ? · Ctrl+C") {
		t.Fatalf("expected compact shortcuts for narrow width, got %q", rendered)
	}
}

func TestWhenHelpRendersWithSidebarItShouldIncludePanelControls(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHelp(100, true, false, false, theme)

	if !strings.Contains(rendered, "Tab") {
		t.Fatalf("expected Tab shortcut, got %q", rendered)
	}
	if !strings.Contains(rendered, "←/→ fold") {
		t.Fatalf("expected fold shortcut, got %q", rendered)
	}
}

func TestWhenHelpRendersWithOverlayOpenItShouldShowCloseHint(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHelp(100, true, false, true, theme)

	if !strings.Contains(rendered, "Press ? or Esc to close") {
		t.Fatalf("expected close hint for overlay, got %q", rendered)
	}
}
