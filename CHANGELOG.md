# Changelog

All notable changes to this project are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

## [Unreleased]

### Added

- `codegentic doctor` — environment and config self-diagnosis
- `read_file` and `write_file` tools
- Human-readable validation errors with flag hints and examples
- [mock] and [auto-approve] badges in TUI header
- Sidebar: provider, mode (mock/real), auto-approve status
- Approval prompt shows tool name and permission (e.g. "Approve write_file (write)?")
- One-shot mode prints `[auto-approve] Tools will run without confirmation.` when enabled
- Ollama support: OpenAI provider with localhost base URL works without API key
- docs/ERROR-CONTRACT.md — exit codes and error behavior
- docs/TOOLING-SCOPE.md — tool permissions, shell/net out of scope
- .github/workflows/verify.yml — CI runs make verify on push/PR

### Changed

- AGENT-LOOP.md updated for current permissions and approval flow
- SESSION_SUMMARY.md archived
