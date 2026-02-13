package openai

import (
	"fmt"
	"strings"

	"github.com/codegentic/codegentic/internal/providers"
)

const defaultModel = "gpt-4o-mini"

type chatCompletionsRequest struct {
	Model    string        `json:"model"`
	Stream   bool          `json:"stream"`
	Messages []chatMessage `json:"messages"`
	Tools    []chatTool    `json:"tools,omitempty"`
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
}

type chatTool struct {
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type chatFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Arguments   string          `json:"arguments,omitempty"`
	Parameters  schemaContainer `json:"parameters,omitempty"`
}

type schemaContainer struct {
	Type       string                 `json:"type"`
	Properties map[string]schemaField `json:"properties"`
	Required   []string               `json:"required,omitempty"`
}

type schemaField struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

type chatToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function chatFunction `json:"function"`
}

type streamChunk struct {
	Choices []streamChoice `json:"choices"`
}

type streamChoice struct {
	Delta        streamDelta `json:"delta"`
	FinishReason *string     `json:"finish_reason"`
}

type streamDelta struct {
	Content   string                `json:"content"`
	ToolCalls []streamToolCallDelta `json:"tool_calls"`
}

type streamToolCallDelta struct {
	Index    int                 `json:"index"`
	ID       string              `json:"id"`
	Type     string              `json:"type"`
	Function streamFunctionDelta `json:"function"`
}

type streamFunctionDelta struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAIErrorEnvelope struct {
	Error openAIErrorBody `json:"error"`
}

type openAIErrorBody struct {
	Message string `json:"message"`
}

type toolCallAccumulator struct {
	Index int
	ID    string
	Name  string
	Input strings.Builder
}

func schemaFromProvider(schema any) schemaContainer {
	if schema == nil {
		return schemaContainer{Type: "object", Properties: map[string]schemaField{}}
	}
	m, ok := schema.(map[string]any)
	if !ok {
		return schemaContainer{Type: "object", Properties: map[string]schemaField{}}
	}
	out := schemaContainer{
		Type:       "object",
		Properties: make(map[string]schemaField),
	}
	if t, ok := m["type"].(string); ok && t != "" {
		out.Type = t
	}
	if p, ok := m["properties"].(map[string]any); ok {
		for k, v := range p {
			f := schemaField{Type: "string"}
			if vm, ok := v.(map[string]any); ok {
				if vt, ok := vm["type"].(string); ok {
					f.Type = vt
				}
				if vd, ok := vm["description"].(string); ok {
					f.Description = vd
				}
			}
			out.Properties[k] = f
		}
	}
	if r, ok := m["required"].([]any); ok {
		for _, v := range r {
			if s, ok := v.(string); ok {
				out.Required = append(out.Required, s)
			}
		}
	}
	return out
}

func buildChatCompletionsRequest(req providers.Request, configuredModel string) (chatCompletionsRequest, error) {
	model := strings.TrimSpace(configuredModel)
	if model == "" {
		model = defaultModel
	}

	messages := make([]chatMessage, 0, len(req.Messages)+len(req.ToolResults)+2)
	if strings.TrimSpace(req.SystemPrompt) != "" {
		messages = append(messages, chatMessage{Role: "system", Content: req.SystemPrompt})
	}
	for _, message := range req.Messages {
		role := strings.ToLower(strings.TrimSpace(message.Role))
		switch role {
		case "user", "assistant":
		default:
			continue
		}
		messages = append(messages, chatMessage{
			Role:    role,
			Content: message.Content,
		})
	}

	if len(req.ToolResults) > 0 {
		assistantCalls := make([]chatToolCall, 0, len(req.ToolResults))
		toolMessages := make([]chatMessage, 0, len(req.ToolResults))
		for i, result := range req.ToolResults {
			callID := fmt.Sprintf("tool_result_%d", i+1)
			name := strings.TrimSpace(result.Name)
			if name == "" {
				name = "tool_call"
			}
			arguments := strings.TrimSpace(result.Input)
			if arguments == "" {
				arguments = "{}"
			}

			assistantCalls = append(assistantCalls, chatToolCall{
				ID:   callID,
				Type: "function",
				Function: chatFunction{
					Name:      name,
					Arguments: arguments,
				},
			})

			toolOutput := result.Output
			if strings.TrimSpace(result.Error) != "" {
				toolOutput = "error: " + result.Error
			}
			if strings.TrimSpace(toolOutput) == "" {
				toolOutput = "{}"
			}
			toolMessages = append(toolMessages, chatMessage{
				Role:       "tool",
				ToolCallID: callID,
				Content:    toolOutput,
			})
		}

		messages = append(messages, chatMessage{
			Role:      "assistant",
			ToolCalls: assistantCalls,
		})
		messages = append(messages, toolMessages...)
	}

	if len(messages) == 0 {
		return chatCompletionsRequest{}, fmt.Errorf("openai request requires at least one message")
	}

	tools := make([]chatTool, 0, len(req.Tools))
	for _, tool := range req.Tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			continue
		}
		params := schemaFromProvider(tool.InputSchema)
		tools = append(tools, chatTool{
			Type: "function",
			Function: chatFunction{
				Name:        name,
				Description: strings.TrimSpace(tool.Description),
				Parameters:  params,
			},
		})
	}

	return chatCompletionsRequest{
		Model:    model,
		Stream:   true,
		Messages: messages,
		Tools:    tools,
	}, nil
}
