# Real Agent Loop

Build the streaming agent loop that replaces the current echo behavior (`I heard: ...`) with real provider-backed responses and tool execution.

## What exists today

- `internal/providers/provider.go` — `Provider` interface with sync `Complete(ctx, Request) (Response, error)`
- `internal/agent/loop.go` — `Loop` interface with `Respond(ctx, string) ([]Event, error)`
- `internal/tools/registry.go` — `Registry` with `Register`, `Get`, `List`
- `internal/tui/model.go` — root TUI model with `submitInput()` that echoes, `AgentState` tracking (idle/thinking/tool-running/error), `appendMessage()`
- `internal/tui/types.go` — `AgentState` enum, `MessageKind` enum

## Architecture

### Event-driven streaming via channels

The provider streams responses as typed events through a Go channel. The agent loop orchestrates the provider + tool calls. The TUI consumes events via Bubble Tea commands.

```
User types → submitInput() → tea.Cmd starts agent goroutine
                                    ↓
                              Agent Loop goroutine:
                              1. Call provider.Stream()
                              2. Read events from channel
                              3. If ToolCall event → execute tool → append result → call provider again
                              4. If TextDelta → forward to TUI
                              5. If Done → close channel
                                    ↓
                              TUI receives tea.Msg per event
                              → appends/updates messages
                              → updates AgentState
                              → re-renders
```

### New files to create

**`internal/providers/events.go`** — streaming event types:

```go
package providers

type EventKind string

const (
    EventTextDelta     EventKind = "text_delta"
    EventToolCallStart EventKind = "tool_call_start"
    EventToolCallDone  EventKind = "tool_call_done"
    EventThinking      EventKind = "thinking"
    EventError         EventKind = "error"
    EventDone          EventKind = "done"
)

type StreamEvent struct {
    Kind      EventKind
    Content   string
    ToolName  string
    ToolInput string
    ToolOutput string
    ToolError string
}
```

**`internal/providers/provider.go`** — extend the Provider interface:

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, req Request) (Response, error)
    Stream(ctx context.Context, req Request) (<-chan StreamEvent, error)
}
```

Also extend `Request` to carry conversation history:

```go
type Message struct {
    Role    string // "system", "user", "assistant", "tool"
    Content string
    ToolCallID string
    ToolName   string
}

type Request struct {
    SystemPrompt string
    Messages     []Message
    Tools        []ToolDef
}

type ToolDef struct {
    Name        string
    Description string
    InputSchema string
}

type Response struct {
    Content string
}
```

**`internal/providers/echo.go`** — mock provider for testing:

A provider that simulates streaming. When it receives a message:
1. Sends 2-3 `EventTextDelta` events with parts of `"I heard: <input>"` (split into chunks of ~10 chars)
2. If the input contains the word "tool", also sends a `EventToolCallStart` for a fake `search_files` tool, waits briefly, then `EventToolCallDone`
3. Sends `EventDone`
4. Closes the channel

Each event has a small delay (~50ms) between sends to simulate streaming. Respects context cancellation.

This provider should implement the full `Provider` interface. The `Complete` method just joins all stream events.

**`internal/agent/loop.go`** — replace the stub with real orchestration:

```go
package agent

type EventKind string

const (
    EventAssistant    EventKind = "assistant"
    EventToolStart    EventKind = "tool_start"
    EventToolResult   EventKind = "tool_result"
    EventThinking     EventKind = "thinking"
    EventError        EventKind = "error"
    EventDone         EventKind = "done"
)

type Event struct {
    Kind       EventKind
    Content    string
    ToolName   string
    ToolOutput string
}

type Loop struct {
    provider providers.Provider
    tools    *tools.Registry
    history  []providers.Message
    systemPrompt string
}

func NewLoop(provider providers.Provider, toolRegistry *tools.Registry, systemPrompt string) *Loop

func (l *Loop) Run(ctx context.Context, userText string) <-chan Event
```

The `Run` method:
1. Appends the user message to history
2. Starts a goroutine that:
   a. Calls `provider.Stream()` with full history + tool definitions
   b. Reads StreamEvents, translating to agent Events
   c. If a `tool_call_start` event arrives:
      - Sends `EventToolStart` to TUI
      - Looks up tool in registry, executes it
      - Sends `EventToolResult` to TUI
      - Appends tool result to history
      - Calls `provider.Stream()` again (the agentic loop)
   d. Accumulates all `text_delta` into the assistant message
   e. When done, appends assistant message to history
   f. Sends `EventDone`
   g. Closes the output channel
3. Returns the output channel immediately

Maximum 10 tool iterations per turn (prevent infinite loops). If exceeded, send an error event.

### TUI integration

**`internal/tui/model.go`** changes:

Add fields:
```go
type Model struct {
    // ... existing fields ...
    agentLoop    *agent.Loop
    streamCancel context.CancelFunc
    streaming    bool
    pendingText  strings.Builder
    eventCh      <-chan agent.Event
}
```

New tea.Msg types:
```go
type agentEventMsg struct {
    event agent.Event
}

type agentDoneMsg struct{}
```

Modify `NewModel` to accept an `*agent.Loop`:
```go
func NewModel(opts Options, loop *agent.Loop) *Model
```

Modify `submitInput()`:
- Instead of echoing, start the agent loop:
```go
func (m *Model) submitInput() {
    content := strings.TrimSpace(string(m.inputRunes))
    if content == "" || m.streaming {
        return
    }
    m.appendMessage(MessageUser, content)
    m.inputRunes = m.inputRunes[:0]
    m.streaming = true
    m.agentState = AgentStateThinking
    m.pendingText.Reset()
    // return a tea.Cmd that reads from the agent channel
}
```

The tea.Cmd pattern for streaming:
```go
func (m *Model) startStream(userText string) tea.Cmd {
    ctx, cancel := context.WithCancel(context.Background())
    m.streamCancel = cancel
    ch := m.agentLoop.Run(ctx, userText)
    m.eventCh = ch
    return waitForEvent(ch)
}

func waitForEvent(ch <-chan agent.Event) tea.Cmd {
    return func() tea.Msg {
        event, ok := <-ch
        if !ok {
            return agentDoneMsg{}
        }
        return agentEventMsg{event: event}
    }
}
```

Handle `agentEventMsg` in `Update()`:
- `EventAssistant`: append text to `pendingText`, update or create assistant message in `messages` slice
- `EventToolStart`: append tool_call message with "running <name>", set AgentStateToolRunning
- `EventToolResult`: update tool_call message with result or error, set AgentStateThinking
- `EventThinking`: set AgentStateThinking, optionally append thinking text
- `EventError`: append system message with error, set AgentStateError
- After processing any event (except Done): return `waitForEvent(ch)` to continue reading

Handle `agentDoneMsg` in `Update()`:
- Set `streaming = false`, `agentState = AgentStateIdle`
- Finalize the assistant message from `pendingText`
- `scrollToBottom()`

**Cancellation**: When `Ctrl+C` is pressed during streaming, call `m.streamCancel()` instead of `tea.Quit`. Only quit when not streaming.

**Escape key**: Also cancels streaming (same as Ctrl+C during stream).

**Input blocking**: When `streaming == true`, ignore Enter key presses.

### Wire it up in `cmd/codegentic/main.go`

```go
func main() {
    // ... existing flag handling and config ...

    registry := tools.NewRegistry()
    provider := providers.NewEchoProvider()
    loop := agent.NewLoop(provider, registry, "You are Codegentic, an agentic coding assistant.")

    model := tui.NewModel(tui.Options{...}, loop)
    // ... run program ...
}
```

### Update tests

**`internal/tui/model_test.go`**:
- Update `NewModel` calls to pass a nil or mock loop
- The echo test needs to change since submitInput no longer echoes
- Add test: when agentEventMsg with EventAssistant arrives, pendingText accumulates
- Add test: when agentDoneMsg arrives, streaming becomes false
- Add test: when streaming is true, Enter key is ignored

**`internal/agent/loop_test.go`** (new):
- Test: Run with echo provider returns EventAssistant + EventDone
- Test: Run with "tool" keyword triggers EventToolStart + EventToolResult
- Test: Context cancellation stops the loop
- Test: Max 10 tool iterations

**`internal/providers/echo_test.go`** (new):
- Test: Stream returns text delta events and Done
- Test: Stream respects context cancellation

---

## Decisions (no questions needed)

- **Channel-based streaming** over callbacks or iterators — idiomatic Go, works with Bubble Tea cmd pattern
- **Agent loop owns history** — the loop accumulates messages, TUI doesn't manage conversation state
- **Max 10 tool iterations** per turn — prevents infinite loops
- **Ctrl+C during streaming = cancel**, Ctrl+C when idle = quit
- **Escape also cancels** streaming
- **Echo provider** for now — real providers (Anthropic, OpenAI) come in a later phase
- **No new dependencies** — channels + context are stdlib
- **pendingText as strings.Builder** — accumulates chunks, finalized on Done

## Files to create
1. `internal/providers/events.go`
2. `internal/providers/echo.go`
3. `internal/providers/echo_test.go`
4. `internal/agent/loop_test.go`

## Files to modify
1. `internal/providers/provider.go` — extend interface + types
2. `internal/agent/loop.go` — real implementation
3. `internal/tui/model.go` — streaming integration
4. `internal/tui/types.go` — new msg types if needed
5. `cmd/codegentic/main.go` — wire up
6. `internal/tui/model_test.go` — update for new signature

## Do NOT change
- `internal/tui/styles/` — no visual changes
- `internal/tui/components/` — no rendering changes
- `internal/tui/view.go` — no layout changes
- `internal/config/` — no config changes
- `internal/tools/registry.go` — keep the interface, don't add tools yet

## Validation
1. `go build ./cmd/codegentic` — zero errors
2. `go vet ./...` — clean
3. `go test ./...` — all pass
4. Run binary, type message → see streamed response appear chunk by chunk
5. Type message with "tool" → see tool start/result events in chat
6. Press Ctrl+C during streaming → cancels, returns to idle
7. Press Escape during streaming → same cancel behavior
8. Cannot send new message while streaming
