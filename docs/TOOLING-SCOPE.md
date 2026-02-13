# Tooling Scope

## First-class tools (implemented)

| Tool | Permission | Approval | Purpose |
|------|------------|----------|---------|
| read_file | read | no | Read file contents from workspace |
| write_file | write | yes | Create or overwrite files in workspace |
| edit_file | write | yes | Search-replace edit (safer than full overwrite) |
| echo_tool | read | no | Simulated lookup (dev/testing) |

## Permissions model

| Permission | Risk | Approval | Status |
|------------|------|----------|--------|
| read | low | no | Implemented (read_file) |
| write | high | yes | Implemented (write_file) |
| shell | high | yes | **Out of scope** — not implemented |
| net | high | yes | **Out of scope** — not implemented |

## Shell and net: out of scope

The permission model supports `shell` and `net` for future use. Tools with these permissions would require approval. **No shell or net tools are implemented today.**

Product position: read and write are the core for coding workflows. Shell and net are higher risk and not in scope until we have:

- Safe defaults (cwd, env, timeout, max output)
- Tidy logging and observability
- Protection against hangs

If you need shell/net-style behavior, consider external skills via the skills directory.
