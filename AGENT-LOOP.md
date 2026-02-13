# Agent Loop — Current Implementation

This document describes the streaming agent loop as implemented in the codebase.

## Architecture

### Event-driven streaming via channels

```
User input → submitInput() → loop.RunTurn()
                                    ↓
                              RuntimeLoop goroutine:
                              1. Call provider.Stream()
                              2. Read provider events (text, tool_call, thinking, error, done)
                              3. If tool call → request approval (if permission requires it) → execute tool → append result → call provider again
                              4. Emit agent.Event to TUI channel
                              5. If Done → close channel
                                    ↓
                              TUI receives tea.Msg per event
                              → appends/updates messages
                              → updates AgentState
                              → re-renders
```

### Key packages

- **`internal/agent`** — `Loop` interface with `RunTurn(ctx, userText) (<-chan Event, error)`. `RuntimeLoop` orchestrates provider + tools, emits `Event` (text_chunk, tool_call_start, tool_call_done, tool_approval_needed, thinking, error, done).
- **`internal/providers`** — `Provider` with `Stream(ctx, Request) (<-chan StreamEvent, error)`. Implementations: mock, openai, anthropic. OpenAI and Anthropic use real HTTP SSE; mock is deterministic and local.
- **`internal/tools`** — `Registry`, `Tool`, `SkillTool`, `Approver`. Permission model (read/write/shell/net) and human-in-the-loop approval.
- **`internal/tui`** — Bubble Tea model consumes agent events, renders chat, sidebar, approval prompts.

### Event kinds

| EventKind            | Purpose                                      |
|----------------------|----------------------------------------------|
| EventTextChunk       | Assistant text delta                         |
| EventToolCallStart   | Tool execution started                       |
| EventToolCallDone    | Tool execution finished                      |
| EventToolApprovalNeeded | User approval required (y/n)             |
| EventThinking        | Provider thinking / processing              |
| EventError           | Error occurred                               |
| EventDone            | Stream finished                              |

### Tool / skill platform

- **Permissions**: `read`, `write`, `shell`, `net`. Read-only tools run without approval; write/shell/net require approval unless `--auto-approve` is set.
- **Approval gate**: When a tool with `RequiresApproval()` is invoked, the loop emits `EventToolApprovalNeeded` and blocks until the user approves or denies via the TUI (or via `Approver` in one-shot mode).
- **Auto-approve**: With `--auto-approve`, the loop uses `AutoApprover` instead of interactive approval; all tools run without prompting. The UI shows a `[auto-approve]` badge when active.
- **Approver**: `AutoApprover` (one-shot or when `--auto-approve`) or interactive via TUI `EventToolApprovalNeeded`.
- **Skills**: Tools can be loaded from directories (per-repo `.codegentic/skills`, per-user `~/.codegentic/skills`) via manifest files. See `internal/tools/skills`.

### Where approvals fire

- Approvals fire **before** tool execution when the tool’s permission is `write`, `shell`, or `net`.
- The TUI shows "Approve? [y/n]" and the tool name + input summary.
- If denied, the loop reports the denial and continues; the agent receives the denial as tool output and can adapt.

### Policy

- `MaxToolIterations` (default 10)
- `ProviderTimeout`, `ToolTimeout`
- `ProviderMaxRetries`, `ToolMaxRetries`, `RetryBackoff`

## Verification

```bash
make build
./codegentic chat --prompt "hello"           # one-shot, mock provider
./codegentic                                 # interactive TUI
./codegentic chat --prompt "tool"            # triggers tool use
./codegentic --auto-approve                  # skip approval prompts
./codegentic config show                     # show effective config
```
