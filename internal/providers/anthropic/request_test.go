package anthropic

import (
	"testing"

	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenBuildingMessagesRequestItShouldMapSystemAndMessages(t *testing.T) {
	req := providers.Request{
		SystemPrompt: "  system prompt  ",
		Messages: []providers.Message{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "world"},
		},
	}

	out, err := buildMessagesRequest(req, "claude-3-5-sonnet", nil, nil)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if out.Model != "claude-3-5-sonnet" {
		t.Fatalf("expected model claude-3-5-sonnet, got %q", out.Model)
	}
	if out.System != "system prompt" {
		t.Fatalf("expected trimmed system prompt, got %q", out.System)
	}
	if len(out.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(out.Messages))
	}
	if out.Messages[0].Role != "user" || out.Messages[0].Content != "hello" {
		t.Fatalf("unexpected first message: %+v", out.Messages[0])
	}
	if out.Messages[1].Role != "assistant" || out.Messages[1].Content != "world" {
		t.Fatalf("unexpected second message: %+v", out.Messages[1])
	}
}
