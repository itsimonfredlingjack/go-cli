# Codegentic Error Contract

Exit codes and error behavior are consistent across the CLI.

## Exit codes

| Code | Meaning | Examples |
|------|---------|----------|
| 0 | Success | Chat completed, config shown, version printed |
| 1 | Runtime error | Provider failure, tool error, config load failure |
| 2 | Usage error | Validation failure, unknown flag, missing required |

## Usage errors (exit 2)

- **Validation**: Invalid flag values (e.g. `--timeout x`). Message includes flag name, what's wrong, example fix, and `See: codegentic --help` or `codegentic chat --help`.
- **Unknown command/flag**: From Cobra. Triggers exit 2 and "Use --help for usage."
- **Multiple validation failures**: All shown at once, one fix hint each.

## Runtime errors (exit 1)

- **Provider**: Auth (missing key), rate limit, timeout, model error. Message describes the failure.
- **Tool**: Execution failed, permission denied, path outside workspace. Tool name and reason in message.
- **Config**: Load or merge failure. Path to problematic file when applicable.

## Policy vs runtime

- **Policy** (what is configured): Approval requirements (read vs write/shell/net), auto-approve on/off. Shown in sidebar and doctor.
- **Runtime** (what happened): User denied, tool failed, provider errored. Shown in events and output.

## Help pointers

- Global flags: `See: codegentic --help`
- Chat flags: `See: codegentic chat --help`
- On exit 2: "Use --help for usage." is always appended.
