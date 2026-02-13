# Session Summary

> **Status: Archived.** This file captured a point-in-time snapshot. For current behavior, see `AGENT-LOOP.md` and `CLAUDE.md`. Session summaries and UI state are persisted per session via `tui.SaveUIState` / `tui.LoadUIState`; the sidebar collapse state and focus are restored when you restart the same session name.

---

Date: 2026-02-13
Repo: `03-GO-CLI`

## What was in place at archive time

- Agent loop with streaming, tool calls, approval gates.
- Tool permissions (read/write/shell/net) and skills platform.
- `--auto-approve` and provider status (mock badge, Ollama support).
- Human-readable validation errors.
