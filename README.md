# Codegentic

Go CLI + TUI for an agentic coding loop with pluggable providers (`mock`, `openai`, `anthropic`).

## Build

```bash
go build ./cmd/codegentic
```

## Run

```bash
./codegentic
```

## Commands

```bash
codegentic chat [--prompt "hello"] [--timeout 5s] [--auto-approve]
codegentic config show
codegentic doctor          # environment and config self-diagnosis
codegentic version
codegentic completion [bash|zsh|fish|powershell]
```

Root flags:

```bash
--config
--app
--model
--session
--provider
--provider-base-url
--provider-api-key-env
--version
```

## Shell completion

Bash:

```bash
codegentic completion bash > /etc/bash_completion.d/codegentic
```

Zsh:

```bash
mkdir -p "${fpath[1]}"
codegentic completion zsh > "${fpath[1]}/_codegentic"
```

Fish:

```bash
mkdir -p ~/.config/fish/completions
codegentic completion fish > ~/.config/fish/completions/codegentic.fish
```

PowerShell:

```powershell
codegentic completion powershell | Out-String | Invoke-Expression
```

## Behavior

- TUI: header + scrollable chat + input + help footer.
- `chat --prompt` runs one-shot mode without starting TUI.
- Default provider is `mock`.
- Non-default providers activate only when selected via config/env/flags.

## Input sanitization

User prompt input is sanitized before execution:

- outer whitespace is trimmed
- unsafe ASCII control characters are removed
- regular text, tabs, and newlines are preserved

This applies to both CLI prompt mode and interactive TUI send flow.

## Config

Precedence:

1. defaults
2. `~/.codegentic/config.toml`
3. `./codegentic.toml`
4. extra file from `--config` (if supplied)

Supported keys:

```toml
app_name = "Codegentic"
model_name = "placeholder-model"
session_name = "default-session"

provider_name = "mock" # mock | openai | anthropic
provider_base_url = ""
provider_api_key_env = ""

provider_timeout = "20s"
tool_timeout = "10s"
provider_max_retries = 2
tool_max_retries = 2
retry_backoff = "200ms"
```

## Error contract

Exit codes: 0 (success), 1 (runtime error), 2 (usage/validation error). See [docs/ERROR-CONTRACT.md](docs/ERROR-CONTRACT.md).

## Tooling

Built-in tools: `read_file`, `write_file`, `echo_tool`. Shell and net are out of scope. See [docs/TOOLING-SCOPE.md](docs/TOOLING-SCOPE.md).

## Verify locally

```bash
go test ./...
make lint-fix
make verify
```
