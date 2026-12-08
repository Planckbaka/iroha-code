<!-- Parent: ../AGENTS.md -->
<!-- Generated: 2026-06-05 | Updated: 2026-06-05 -->

# cmd

## Purpose
Application entry points. Each subdirectory is a standalone binary with its own `main()` function.

## Subdirectories
| Directory | Purpose |
|-----------|---------|
| `iroha/` | Primary CLI binary — flag parsing, config resolution, runner init, TUI launch (see `iroha/AGENTS.md`) |

## For AI Agents

### Working In This Directory
- Each subdirectory produces one binary via `go build -o iroha ./cmd/iroha`
- Keep `main.go` files thin — delegate to `pkg/` packages
- `cmd/iroha` parses flags in `cli.go` and keeps `main.go` as orchestration. Headless execution lives in `pkg/agent`. `iroha marketplace`, `iroha version`, and `iroha update` are dispatched before flag parsing. `--version` is a flag. `-p` stays plan mode and `-P` stays print mode.

### Testing Requirements
- `cmd/iroha` has flag and headless-output tests (`go test ./cmd/iroha/`)
- Build verification: `go build -o /dev/null ./cmd/iroha`

### Common Patterns
- Flag parsing for provider, model, API key, base URL, API format, session, permission mode
- Config file resolution with CLI flag > env var > config file > wizard priority chain
- Teammate mode for multi-agent IPC via `--teammate` and `--socket` flags
