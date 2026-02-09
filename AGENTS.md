# Repository Guidelines

## Project structure & module organization
This repository is a Go CLI app with a small, focused package layout. Use
`cmd/codegentic/main.go` as the entry point. Keep domain logic in `internal/`:
`internal/tui` (model/view/components/styles), `internal/config` (config loading
and precedence), `internal/tools` (tool registry), and supporting packages such
as `internal/agent` and `internal/providers`. Place tests next to code using
`*_test.go` files.

## Build, test, and development commands
Use these commands from the repository root:

- `go build ./cmd/codegentic`: Build the CLI binary (`./codegentic`).
- `go run ./cmd/codegentic --help`: Run without building to verify flags.
- `./codegentic`: Start the TUI after building.
- `go test ./...`: Run all unit tests.
- `go test ./... -cover`: Run tests with coverage output.
- `gofmt -w ./cmd ./internal`: Format source files.
- `go vet ./...`: Run static checks.

## Coding style & naming conventions
Target Go `1.24.2` (see `go.mod`) and keep code `gofmt`-clean. Use idiomatic Go
naming: exported symbols in `CamelCase`, internal symbols in `camelCase`.
Preserve clear package boundaries and prefer small, focused functions. Keep CLI
behavior explicit in `cmd/codegentic/main.go` and configuration behavior in
`internal/config`.

## Testing guidelines
Use the standard `testing` package. Follow the existing naming pattern:
`TestWhen<Condition>ItShould<Outcome>` (for example,
`TestWhenNoConfigFilesExistItShouldReturnDefaults`). Cover edge cases for config
precedence, input handling, and scroll/state bounds in TUI behavior.

## Commit & pull request guidelines
Git metadata is not included in this workspace snapshot, so follow Conventional
Commits for consistency: `feat:`, `fix:`, `docs:`, `test:`, `refactor:`.
Keep commits scoped to one logical change. For pull requests, include:

- A short summary of what changed and why.
- Verification steps and commands run (for example, `go test ./...`).
- Any user-visible TUI impact, with screenshots or terminal captures if useful.
- Linked issue or task reference when available.

## Configuration tips
Config precedence is: defaults, then `~/.codegentic/config.toml`, then
`./codegentic.toml`. Keep only non-sensitive values in config files.
