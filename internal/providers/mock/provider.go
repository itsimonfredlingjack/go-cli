package mock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/codegentic/codegentic/internal/providers"
)

const defaultDelay = 80 * time.Millisecond

// Provider is a deterministic mock provider used for local streaming development.
type Provider struct {
	delay time.Duration
}

// NewProvider creates a mock provider with configurable inter-event delay.
func NewProvider(delay time.Duration) *Provider {
	if delay <= 0 {
		delay = defaultDelay
	}
	return &Provider{delay: delay}
}

// Name returns the provider identity.
func (p *Provider) Name() string {
	return "mock-echo"
}

// Complete joins text chunks from Stream into one response.
func (p *Provider) Complete(ctx context.Context, req providers.Request) (providers.Response, error) {
	stream, err := p.Stream(ctx, req)
	if err != nil {
		return providers.Response{}, err
	}

	var out strings.Builder
	for event := range stream {
		if event.Kind == providers.EventTextChunk {
			out.WriteString(event.Text)
		}
		if event.Kind == providers.EventError {
			return providers.Response{}, errors.New(event.Text)
		}
	}

	return providers.Response{Content: out.String()}, nil
}

// Stream emits deterministic mock events for normal/tool/error flows.
func (p *Provider) Stream(ctx context.Context, req providers.Request) (<-chan providers.StreamEvent, error) {
	out := make(chan providers.StreamEvent)
	go func() {
		defer close(out)

		prompt := lastUserPrompt(req.Messages)
		lower := strings.ToLower(prompt)

		if !p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventThinking, Text: "Thinking..."}) {
			return
		}

		switch {
		case strings.Contains(lower, "error"):
			if !p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventError, Text: "Simulated provider error"}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "tool") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "echo_tool",
				ToolInput: prompt,
				Text:      "Need tool result",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "write") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "write_file",
				ToolInput: `{"path":"test.txt","content":"hello"}`,
				Text:      "Proposing write",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "read") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "read_file",
				ToolInput: `{"path":"main.go"}`,
				Text:      "Reading file",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "list") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "list_dir",
				ToolInput: `{"path":"."}`,
				Text:      "Listing dir",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "grep") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "grep",
				ToolInput: `{"pattern":"func main","path":"."}`,
				Text:      "Searching",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return

		case strings.Contains(lower, "edit") && len(req.ToolResults) == 0:
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallStart,
				ToolName:  "edit_file",
				ToolInput: `{"path":"main.go","old_string":"package main","new_string":"package main"}`,
				Text:      "Editing file",
			}) {
				return
			}
			p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
			return
		}

		if len(req.ToolResults) > 0 {
			last := req.ToolResults[len(req.ToolResults)-1]
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind:      providers.EventToolCallDone,
				ToolName:  last.Name,
				ToolInput: last.Input,
				Text:      "Tool result received",
			}) {
				return
			}
		}

		reply := p.responseFor(prompt, req.ToolResults)
		for _, chunk := range splitChunks(reply, 10) {
			if !p.emit(ctx, out, providers.StreamEvent{
				Kind: providers.EventTextChunk,
				Text: chunk,
			}) {
				return
			}
		}

		p.emit(ctx, out, providers.StreamEvent{Kind: providers.EventDone})
	}()
	return providers.EnforceStreamContract(ctx, out), nil
}

func (p *Provider) responseFor(prompt string, toolResults []providers.ToolResult) string {
	if len(toolResults) == 0 {
		return "I heard: " + prompt
	}

	last := toolResults[len(toolResults)-1]
	if last.Error != "" {
		return fmt.Sprintf("Tool %s failed: %s", last.Name, last.Error)
	}
	return fmt.Sprintf("Tool %s output: %s", last.Name, last.Output)
}

func (p *Provider) emit(ctx context.Context, out chan<- providers.StreamEvent, event providers.StreamEvent) bool {
	select {
	case <-ctx.Done():
		return false
	default:
	}

	select {
	case <-ctx.Done():
		return false
	case out <- event:
	}

	timer := time.NewTimer(p.delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func lastUserPrompt(messages []providers.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			return messages[i].Content
		}
	}
	return ""
}

func splitChunks(text string, size int) []string {
	if size <= 0 || len(text) <= size {
		return []string{text}
	}

	chunks := make([]string, 0, (len(text)+size-1)/size)
	for len(text) > size {
		chunks = append(chunks, text[:size])
		text = text[size:]
	}
	if text != "" {
		chunks = append(chunks, text)
	}
	return chunks
}
