package components

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

func TestWhenHeaderRendersInNarrowWidthItShouldStayWithinWidth(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"thinking",
		"",
		"Drafting response",
		12345,
		30,
		theme,
	)

	lines := strings.Split(rendered, "\n")
	for _, line := range lines {
		if lipgloss.Width(line) > 30 {
			t.Fatalf("expected line width <= 30, got %d in %q", lipgloss.Width(line), line)
		}
	}
}

func TestWhenHeaderRendersInCompactWidthItShouldPreserveAppAndState(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"thinking",
		"",
		"Drafting response",
		1200,
		34,
		theme,
	)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "Codegentic") {
		t.Fatalf("expected app name in compact header, got %q", plain)
	}
	if !strings.Contains(plain, "THINK") {
		t.Fatalf("expected compact thinking label in header, got %q", plain)
	}
}

func TestWhenHeaderHasSufficientWidthItShouldIncludeTokenCounter(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"idle",
		"",
		"Ready",
		12345,
		120,
		theme,
	)

	if !strings.Contains(rendered, "tokens") {
		t.Fatalf("expected tokens counter in header, got %q", rendered)
	}
}

func TestWhenHeaderRendersWhileBusyItShouldIncludeCancelHint(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"thinking",
		"",
		"Drafting response",
		42,
		160,
		theme,
	)

	if !strings.Contains(rendered, "Busy, press Esc to cancel") {
		t.Fatalf("expected busy cancel hint in header, got %q", rendered)
	}
}
