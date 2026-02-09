package openai

import (
	"encoding/json"
	"testing"

	"github.com/codegentic/codegentic/internal/providers"
)

func TestWhenModelIsEmptyItShouldFallbackToDefaultModel(t *testing.T) {
	req, err := buildChatCompletionsRequest(providers.Request{
		Messages: []providers.Message{{Role: "user", Content: "hello"}},
	}, "")
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if req.Model != defaultModel {
		t.Fatalf("expected default model %q, got %q", defaultModel, req.Model)
	}
	if !req.Stream {
		t.Fatalf("expected stream=true")
	}
}

func TestWhenRequestHasToolsAndToolResultsItShouldRenderOpenAICompatiblePayload(t *testing.T) {
	request, err := buildChatCompletionsRequest(providers.Request{
		SystemPrompt: "system",
		Messages: []providers.Message{
			{Role: "user", Content: "prompt"},
		},
		Tools: []providers.ToolDefinition{
			{Name: "read_file", Description: "Read a file"},
		},
		ToolResults: []providers.ToolResult{
			{Name: "read_file", Input: `{"path":"main.go"}`, Output: "ok"},
		},
	}, "gpt-test")
	if err != nil {
		t.Fatalf("build request: %v", err)
	}

	if request.Model != "gpt-test" {
		t.Fatalf("expected configured model gpt-test, got %q", request.Model)
	}
	if len(request.Tools) != 1 {
		t.Fatalf("expected one tool, got %d", len(request.Tools))
	}
	if request.Tools[0].Type != "function" {
		t.Fatalf("expected function tool type, got %q", request.Tools[0].Type)
	}

	hasAssistantToolCalls := false
	hasToolMessage := false
	for _, message := range request.Messages {
		if message.Role == "assistant" && len(message.ToolCalls) == 1 {
			hasAssistantToolCalls = true
		}
		if message.Role == "tool" && message.ToolCallID != "" {
			hasToolMessage = true
		}
	}
	if !hasAssistantToolCalls {
		t.Fatalf("expected assistant message with tool_calls")
	}
	if !hasToolMessage {
		t.Fatalf("expected tool role message with tool_call_id")
	}

	if _, err := json.Marshal(request); err != nil {
		t.Fatalf("marshal request: %v", err)
	}
}

func TestWhenRequestHasNoEligibleMessagesItShouldReturnError(t *testing.T) {
	_, err := buildChatCompletionsRequest(providers.Request{
		Messages: []providers.Message{
			{Role: "tool", Content: "tool-output"},
		},
	}, "gpt-test")
	if err == nil {
		t.Fatalf("expected error")
	}
}
