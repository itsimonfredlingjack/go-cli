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
		"openai",
		"thinking",
		"",
		"Drafting response",
		12345,
		30,
		false,
		0,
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
		"openai",
		"thinking",
		"",
		"Drafting response",
		1200,
		34,
		false,
		0,
		theme,
	)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "Codegentic") {
		t.Fatalf("expected app name in compact header, got %q", plain)
	}
	if !strings.Contains(plain, "RUNNING") {
		t.Fatalf("expected compact running label in header, got %q", plain)
	}
}

func TestWhenHeaderHasSufficientWidthItShouldIncludeTokenCounter(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"openai",
		"idle",
		"",
		"Ready",
		12345,
		140,
		false,
		0,
		theme,
	)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "TOKENS") && !strings.Contains(plain, "12") {
		t.Fatalf("expected token counter in header, got %q", plain)
	}
}

func TestWhenHeaderRendersWhileBusyItShouldIncludeCancelHint(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"gpt-5.3-codex",
		"default-session",
		"openai",
		"thinking",
		"",
		"Drafting response",
		42,
		160,
		false,
		0,
		theme,
	)

	if !strings.Contains(rendered, "Esc cancel") {
		t.Fatalf("expected busy cancel hint in header, got %q", rendered)
	}
}

func TestWhenProviderIsMockItShouldRenderMockBadgeInHeader(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderHeader(
		"Codegentic",
		"placeholder-model",
		"default-session",
		"mock",
		"idle",
		"",
		"Ready",
		0,
		160,
		false,
		0,
		theme,
	)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "MODE") || !strings.Contains(plain, "mock") {
		t.Fatalf("expected MODE mock when provider is mock, got %q", plain)
	}
}
