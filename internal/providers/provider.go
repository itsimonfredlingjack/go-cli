package providers

import "context"

// Message is one provider-facing conversation message.
type Message struct {
	Role    string
	Content string
}

// ToolDefinition describes one tool the provider may request.
type ToolDefinition struct {
	Name        string
	Description string
	Permission  string // "read", "write", "shell", "net"
	InputSchema any    // JSON Schema object for parameters; nil = empty object
}

// ToolResult captures one tool execution result from the loop.
type ToolResult struct {
	Name   string
	Input  string
	Output string
	Error  string
}

// Request carries the full provider input for one streamed call.
type Request struct {
	SystemPrompt string
	Messages     []Message
	Tools        []ToolDefinition
	ToolResults  []ToolResult
}

// Response is a minimal non-streaming provider response placeholder.
type Response struct {
	Content string
}

// StreamEventKind describes one streamed provider output.
type StreamEventKind string

const (
	EventTextChunk     StreamEventKind = "text_chunk"
	EventToolCallStart StreamEventKind = "tool_call_start"
	EventToolCallDone  StreamEventKind = "tool_call_done"
	EventThinking      StreamEventKind = "thinking"
	EventError         StreamEventKind = "error"
	EventDone          StreamEventKind = "done"
)

// StreamEvent is one provider streaming event.
type StreamEvent struct {
	Kind      StreamEventKind
	Text      string
	ToolName  string
	ToolInput string
}

// Provider is the interface for model providers.
//
// Stream contract:
//   - emit zero or more non-terminal events first
//   - emit exactly one terminal event (EventDone or EventError)
//   - close the stream channel after terminal emission
//   - honor context cancellation and stop emitting promptly
type Provider interface {
	Name() string
	Complete(ctx context.Context, req Request) (Response, error)
	Stream(ctx context.Context, req Request) (<-chan StreamEvent, error)
}
