package components

import (
	"strings"
	"testing"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

func TestWhenInputRendersItShouldIncludeActivityIndicator(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderInput("", "◆", false, 80, true, theme)

	if !strings.Contains(rendered, "◆") {
		t.Fatalf("expected activity indicator in rendered input, got %q", rendered)
	}
}

func TestWhenStreamingInputRendersItShouldShowCancelHintInPromptArea(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderInput("", "◆", true, 80, true, theme)

	if !strings.Contains(rendered, "Busy, press Esc to cancel") {
		t.Fatalf("expected busy cancel hint in input area, got %q", rendered)
	}
}

func TestWhenInputRendersInNarrowWidthItShouldUseCompactPlaceholder(t *testing.T) {
	theme := styles.NewTheme()

	rendered := RenderInput("", "◆", false, 40, true, theme)

	if !strings.Contains(rendered, "Describe a task...") {
		t.Fatalf("expected compact placeholder in narrow width, got %q", rendered)
	}
}
