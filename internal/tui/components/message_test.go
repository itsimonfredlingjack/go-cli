package components

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/codegentic/codegentic/internal/tui/styles"
)

func TestWhenAssistantMessageContainsMarkdownItShouldRenderWithoutLayoutBreaks(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageAssistant,
		Content:   "### Plan\n- Step one\n- Step two\n`go test ./...`",
		Timestamp: time.Now(),
	}, 42)

	if strings.TrimSpace(rendered) == "" {
		t.Fatal("expected non-empty rendered output")
	}

	lines := strings.Split(rendered, "\n")
	foundBorder := false
	for _, line := range lines {
		if lipgloss.Width(line) > 42 {
			t.Fatalf("expected line width <= 42, got %d in %q", lipgloss.Width(line), line)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "│" {
			t.Fatalf("expected no empty border row, got %q", line)
		}
		if strings.Contains(trimmed, "│") || strings.Contains(trimmed, "╭") || strings.Contains(trimmed, "╰") {
			foundBorder = true
		}
	}
	if !foundBorder {
		t.Fatalf("expected assistant message with rounded border")
	}
}

func TestWhenUserMessageContainsBlankLinesItShouldNotRenderEmptyBorderRows(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageUser,
		Content:   "line one\n\nline two",
		Timestamp: time.Now(),
	}, 42)

	lines := strings.Split(rendered, "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "│" {
			t.Fatalf("expected no empty border row, got %q", line)
		}
	}
}

func TestWhenUserMessageIsRenderedItShouldRightAlignWithinWidth(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageUser,
		Content:   "hello",
		Timestamp: time.Now(),
	}, 80)

	lines := strings.Split(rendered, "\n")
	foundRightShift := false
	for _, line := range lines {
		plain := ansi.Strip(line)
		if strings.TrimSpace(plain) == "" {
			continue
		}
		if lipgloss.Width(plain) > 80 {
			t.Fatalf("expected line width <= 80, got %d in %q", lipgloss.Width(plain), plain)
		}
		leadingSpaces := len(plain) - len(strings.TrimLeft(plain, " "))
		if (strings.Contains(plain, "│") || strings.Contains(plain, "╭") || strings.Contains(plain, "╰")) && leadingSpaces > 2 {
			foundRightShift = true
		}
	}
	if !foundRightShift {
		t.Fatalf("expected right-aligned user message within width")
	}
}

func TestWhenAssistantMessageIsRenderedItShouldUseAssistantNameLabel(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme, MessageRendererOptions{AssistantName: "MyAgent"})

	rendered := renderer.Render(Message{
		Kind:      MessageAssistant,
		Content:   "hi",
		Timestamp: time.Now(),
	}, 60)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "MyAgent") {
		t.Fatalf("expected assistant label to contain MyAgent, got %q", plain)
	}
}

func TestWhenToolMessageIsRunningItShouldRenderRunningStatusLabel(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageToolCall,
		Content:   "running read_file scan",
		Timestamp: time.Now(),
	}, 80)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "[RUNNING]") {
		t.Fatalf("expected running status label, got %q", plain)
	}
	if !strings.Contains(plain, "read_file") {
		t.Fatalf("expected tool name in output, got %q", plain)
	}
}

func TestWhenToolMessageIsErrorItShouldRenderErrorStatusLabel(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageToolCall,
		Content:   "error read_file permission denied",
		Timestamp: time.Now(),
	}, 80)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "[ERROR]") {
		t.Fatalf("expected error status label, got %q", plain)
	}
}

func TestWhenToolMessageRendersInNarrowWidthItShouldPrioritizeNameAndStatus(t *testing.T) {
	theme := styles.NewTheme()
	renderer := NewMessageRenderer(theme)

	rendered := renderer.Render(Message{
		Kind:      MessageToolCall,
		Content:   "running read_file scanning repository",
		Timestamp: time.Now(),
	}, 40)

	plain := ansi.Strip(rendered)
	if !strings.Contains(plain, "read_file") {
		t.Fatalf("expected tool name in narrow output, got %q", plain)
	}
	if !strings.Contains(plain, "[RUNNING]") {
		t.Fatalf("expected running status in narrow output, got %q", plain)
	}
	if strings.Contains(plain, "...>") {
		t.Fatalf("expected detail line to be omitted in narrow width, got %q", plain)
	}
}
