package anthropic

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/codegentic/codegentic/internal/providers"
)

func buildMessagesRequest(req providers.Request, model string, toolBlocks []anthropicContentBlock, toolResults []providers.ToolResult) (messagesRequest, error) {
	msgs := make([]anthropicMsg, 0, len(req.Messages)+4)

	if len(toolResults) > 0 && len(toolBlocks) > 0 {
		toolUseBlocks := filterToolUseBlocks(toolBlocks)
		toolContent := make([]anthropicContentBlock, 0, len(toolResults))
		for j, result := range toolResults {
			useID := ""
			if j < len(toolUseBlocks) {
				useID = toolUseBlocks[j].ID
			}
			if useID == "" {
				useID = fmt.Sprintf("toolu_%d", j+1)
			}
			content := result.Output
			if strings.TrimSpace(result.Error) != "" {
				content = "error: " + result.Error
			}
			toolContent = append(toolContent, anthropicContentBlock{
				Type:      "tool_result",
				ToolUseID: useID,
				Content:   content,
			})
		}
		for _, m := range req.Messages {
			role := strings.ToLower(strings.TrimSpace(m.Role))
			switch role {
			case "user":
				msgs = append(msgs, anthropicMsg{Role: "user", Content: m.Content})
			case "assistant":
				msgs = append(msgs, anthropicMsg{Role: "assistant", Content: m.Content})
			case "tool":
				if len(msgs) > 0 && msgs[len(msgs)-1].Role == "assistant" {
					msgs = msgs[:len(msgs)-1]
				}
			}
		}
		msgs = append(msgs, anthropicMsg{Role: "assistant", Content: toolBlocks})
		msgs = append(msgs, anthropicMsg{Role: "user", Content: toolContent})
	} else {
		for _, m := range req.Messages {
			role := strings.ToLower(strings.TrimSpace(m.Role))
			if role == "user" {
				msgs = append(msgs, anthropicMsg{Role: "user", Content: m.Content})
			} else if role == "assistant" {
				msgs = append(msgs, anthropicMsg{Role: "assistant", Content: m.Content})
			}
			// Skip "tool" role - not used when no tool results in this request
		}
	}

	if len(msgs) == 0 {
		return messagesRequest{}, fmt.Errorf("anthropic request requires at least one message")
	}

	out := messagesRequest{
		Model:     model,
		MaxTokens: defaultMaxTokens,
		System:    strings.TrimSpace(req.SystemPrompt),
		Messages:  msgs,
		Stream:    true,
	}

	if len(req.Tools) > 0 {
		tools := make([]anthropicTool, 0, len(req.Tools))
		for _, t := range req.Tools {
			name := strings.TrimSpace(t.Name)
			if name == "" {
				continue
			}
			schema := map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{},
			}
			if t.InputSchema != nil {
				if m, ok := t.InputSchema.(map[string]interface{}); ok {
					schema = m
				}
			}
			tools = append(tools, anthropicTool{
				Name:        name,
				Description: strings.TrimSpace(t.Description),
				InputSchema: schema,
			})
		}
		if len(tools) > 0 {
			out.Tools = tools
			out.ToolChoice = &anthropicToolChoice{Type: "any"}
		}
	}

	return out, nil
}

func filterToolUseBlocks(blocks []anthropicContentBlock) []anthropicContentBlock {
	out := make([]anthropicContentBlock, 0)
	for _, b := range blocks {
		if b.Type == "tool_use" && b.ID != "" {
			out = append(out, b)
		}
	}
	return out
}

func buildEndpoint(baseURL string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("base URL must include scheme and host")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/messages"
	return parsed.String(), nil
}
