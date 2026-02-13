# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

**Codegentic** — A Go CLI + TUI for an agentic coding loop with pluggable AI providers. Uses Cobra for CLI, Bubble Tea v2 for the terminal UI, and a streaming agent loop that orchestrates conversations between users, AI models, and executable tools.

## Build & Development Commands

```bash
make build        # Build binary (output: ./codegentic)
make test         # Run all tests
make vet          # Run go vet
make lint-fix     # Format code with gofmt
make verify       # Full check: test + vet + build

# Run a single test
go test ./internal/agent -run TestLoopName -v

# Run a single package's tests
go test ./internal/tui/... -v

# One-shot mode (no TUI)
./codegentic chat --prompt "hello"

# Interactive TUI
./codegentic
```

Note: The Makefile sets `GOCACHE=/tmp/go-build` for all go commands.

## Architecture

### Dependency Flow

```
cmd/codegentic/main.go  (CLI commands via Cobra, bootstraps DI)
        ↓
internal/di/            (Container wires all dependencies)
        ↓
   ┌────┼────────────┐
   ↓    ↓            ↓
agent/ providers/  tools/
   ↓    ↓            ↓
  tui/ (Bubble Tea model consumes agent.Event channel)
```

### Key Packages

- **`cmd/codegentic`** — Entry point. Defines `chat`, `config show`, `version`, `completion` commands. Constructs the DI container and runs the TUI program.

- **`internal/di`** — Dependency injection container. `NewContainer()` builds the full dependency graph. All components are wired through interfaces (`ConfigLoader`, `ProviderFactory`, `ToolRegistryFactory`, `LoopFactory`, `ProgramRunner`) enabling test substitution.

- **`internal/agent`** — `RuntimeLoop` is the core orchestrator. It streams from a provider, handles tool calls in a loop (up to `MaxToolIterations`), and emits events (`EventTextChunk`, `EventToolCallStart`, `EventToolCallDone`, `EventThinking`, `EventDone`, `EventError`) to a channel consumed by the TUI. Retry logic with exponential backoff is built in, governed by `LoopPolicy`.

- **`internal/providers`** — Provider interface: `Name()`, `Complete()`, `Stream()`. Three implementations:
  - `mock/` — Deterministic echo responses, simulates tool calls based on prompt keywords
  - `openai/` — HTTP SSE streaming adapter (requires `OPENAI_API_KEY`)
  - `anthropic/` — Scaffold, currently delegates to mock

  Error classification system in `contracts.go`: errors are tagged as transient (retry) or permanent (fail fast) using sentinel errors (`ErrAuth`, `ErrRateLimited`, `ErrTimeout`, etc.) and helper functions (`MarkTransient`, `MarkPermanent`).

- **`internal/tools`** — `Registry` manages tools (thread-safe via RWMutex). Tool interface: `Name()`, `Description()`, `Run(ctx, input) (string, error)`. Built-in: `echo_tool`.

- **`internal/tui`** — Bubble Tea v2 Model-Update-View. `model.go` holds state and event handling, `view.go` renders layout (header, chat, sidebar, input, help). Streaming events arrive via channel and are processed as Bubble Tea messages. The sidebar has collapsible sections with keyboard navigation.

- **`internal/config`** — TOML-based config with layered precedence: defaults → `~/.codegentic/config.toml` → `./codegentic.toml` → `--config` flag → CLI flags.

- **`internal/cli/contracts`** — Input validation (struct tags via go-playground/validator) and sanitization (strips control chars, preserves newlines/tabs).

### Streaming Flow

The agent loop sends events to a `chan agent.Event`. The TUI model reads from this channel via Bubble Tea commands (`listenForStreamEvent`). Events drive UI updates:
- `EventTextChunk` → appends text to the current assistant message
- `EventToolCallStart/Done` → shows tool execution with timing
- `EventDone` → finalizes the stream, resets state to idle
- `EventError` → displays error, resets state

Stream cancellation: `Ctrl+C` or `Esc` during streaming calls `cancelStream()` which cancels the context passed to the agent loop.

### Version Injection

Version info is injected at build time via ldflags:
```bash
go build -ldflags="-X main.version=... -X main.commit=... -X main.date=..." ./cmd/codegentic
```

## Testing Patterns

- Tests are co-located (`*_test.go` next to source)
- DI container enables mock injection — tests use `container.WithXxxFactory()` builder methods
- Provider tests validate stream contract: events must end with `EventDone` or `EventError`
- TUI tests create a `Model` and send `tea.Msg` values to `Update()`, then inspect state
- The mock provider is the default, so tests run without API keys

## Config Precedence

1. Built-in defaults
2. `~/.codegentic/config.toml`
3. `./codegentic.toml`
4. Extra file from `--config` flag
5. CLI flags (highest priority)

## Providers

| Provider | Env Var | Status |
|----------|---------|--------|
| `mock` | none | Default, fully functional |
| `openai` | `OPENAI_API_KEY` | Working, HTTP SSE streaming |
| `anthropic` | `ANTHROPIC_API_KEY` | Scaffold only |

Select via `--provider openai` flag or `provider_name` in config TOML.
