<!-- Parent: ../AGENTS.md -->
<!-- Generated: 2026-06-05 | Updated: 2026-06-05 -->

# iroha

## Purpose
Primary CLI entry point. Resolves configuration (flags > env vars > config file > wizard), initializes the agent runner with LLM adapter and tools, and launches the custom Lipgloss/Glamour TUI. Also supports teammate mode for multi-agent IPC.

## Key Files
| File | Description |
|------|-------------|
| `main.go` | Binary entry point — marketplace, version, and update subcommands, config resolution, session resume, TUI or headless launch |
| `cli.go` | Flag parsing for `--print` / `-P`, `--version`, `--output-format`, resume selection, and help text |
| `output.go` | Text and JSON stdout for print mode |

## For AI Agents

### Working In This Directory
- This is the only file that ties all `pkg/` packages together
- Config priority: CLI flags > environment variables > `~/.iroha.json` > interactive wizard > provider defaults
- Two runtime modes: (1) normal TUI mode, (2) teammate mode via `--teammate <name> --socket <path>` for child agent IPC
- `marketplace`, `version`, and `update` run before flag parsing and config loading. They do not start the TUI and do not need an API key. See `pkg/marketplace`, `pkg/version`, and `pkg/update`.
- `--version` prints the same string as `iroha version` and exits before the setup wizard. `-p` / `--plan` stay plan mode. `-P` / `--print` stay headless.
- Session management flags: `--resume` (TUI picker), `--last` (auto-resume recent), `--session <id>`, `--fork <id>`
- Permission mode flags: `--yes`/`-y` (auto), `--plan`/`-p` (read-only), `--default`/`-d` (ask). `-p` is plan mode, not print mode
- Headless flags: `--print`/`-P` run one prompt without the TUI. `--output-format text|json` shapes stdout. `--last` and `--session` resume on that path; `--resume` stays TUI-only
- Trailing CLI args are joined as a startup prompt sent to the agent immediately
- Supported providers: gemini, claude, openai, glm, deepseek, kimi, siliconflow

### Testing Requirements
- `go test ./cmd/iroha/` covers flag parsing, `--version`, headless output, and resume selection
- Runner execution is covered by `pkg/agent` headless tests

## Dependencies

### Internal
- `github.com/Planckbaka/iroha-code/pkg/agent` — Runner creation, session service, teammate mode, permission modes
- `github.com/Planckbaka/iroha-code/pkg/config` — Config loading and interactive wizard
- `github.com/Planckbaka/iroha-code/pkg/llm` — Provider type constants, API format enum
- `github.com/Planckbaka/iroha-code/pkg/marketplace` — registry list, search, install, and uninstall
- `github.com/Planckbaka/iroha-code/pkg/version` — build version string
- `github.com/Planckbaka/iroha-code/pkg/update` — GitHub Release download, checksum, and binary replace
- `github.com/Planckbaka/iroha-code/pkg/tui` — custom Lipgloss/Glamour TUI

### External
- `github.com/google/uuid` — Session ID generation
