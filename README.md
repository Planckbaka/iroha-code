<p align="center">
  <img src="https://img.shields.io/badge/module-github.com%2FPlanckbaka%2Firoha--code-00ADD8?style=for-the-badge&logo=go" alt="Go module">
  <img src="https://img.shields.io/badge/command-iroha-FF75B5?style=for-the-badge&logo=terminal" alt="iroha command">
</p>

<h1 align="center">🍃 iroha code 🍃</h1>

<p align="center">
  <strong>A terminal AI coding agent. Command name <code>iroha</code>.</strong>
  <br>
  <em>Go module <code>github.com/Planckbaka/iroha-code</code>. Interactive TUI, human approval, and local tools.</em>
</p>

<p align="center">
  <a href="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml">
    <img src="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <a href="https://github.com/Planckbaka/iroha-code/releases/tag/v0.1.0">
    <img src="https://img.shields.io/badge/release-v0.1.0-blue" alt="v0.1.0">
  </a>
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go" alt="Go Version">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-Apache--2.0-blue" alt="License">
  </a>
</p>

<p align="center">
  <a href="./README_CN.md"><strong>中文文档</strong></a>
</p>

---

**Iroha** is an interactive terminal agent for the repository you launch it in. The shipped command is `iroha`. The Go module path is `github.com/Planckbaka/iroha-code`. The entry point is `cmd/iroha`.

The interface is a custom terminal UI built with Charm [lipgloss](https://github.com/charmbracelet/lipgloss) and [glamour](https://github.com/charmbracelet/glamour), and a raw screen renderer.

This page describes what the `iroha` binary does in this tree. Slash names that only appear in the autocomplete menu are listed under [Not in this binary yet](#not-in-this-binary-yet).

---

## Install

Go 1.26 or newer. The binary name comes from the `cmd/iroha` directory.

```bash
go install github.com/Planckbaka/iroha-code/cmd/iroha@latest
```

> **Version note:** `@latest`, `install.sh` (when Go is on `PATH`), and the v0.1.0 archives install **v0.1.0**. That build does not include `--print`, `iroha marketplace`, in-session `/model <name>`, `iroha version`, or `iroha update`. Those features are on `main` (`@main`) until the next release (`v0.2.0`). To build `main`:
>
> ```bash
> go install github.com/Planckbaka/iroha-code/cmd/iroha@main
> ```

`go install` writes `iroha` to `$(go env GOBIN)`, or to `$(go env GOPATH)/bin` when `GOBIN` is empty.

### GitHub Release v0.1.0

Release page: <https://github.com/Planckbaka/iroha-code/releases/tag/v0.1.0>

Each archive contains a binary named `iroha`. Assets:

| File | Platform |
| --- | --- |
| [`iroha_0.1.0_darwin_amd64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_darwin_amd64.tar.gz) | macOS amd64 |
| [`iroha_0.1.0_darwin_arm64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_darwin_arm64.tar.gz) | macOS arm64 |
| [`iroha_0.1.0_linux_amd64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_linux_amd64.tar.gz) | Linux amd64 |
| [`iroha_0.1.0_linux_arm64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_linux_arm64.tar.gz) | Linux arm64 |
| [`checksums.txt`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/checksums.txt) | SHA256 checksums |

Later tags that match `v*` are built by [`.github/workflows/release.yml`](.github/workflows/release.yml) with [GoReleaser](.goreleaser.yml). The archive name pattern is `iroha_<version>_<os>_<arch>.tar.gz` for darwin/linux and amd64/arm64.

### Installer script

```bash
curl -fsSL https://raw.githubusercontent.com/Planckbaka/iroha-code/main/install.sh | sh
```

When `go` is on `PATH`, the script runs the `go install` command above. When `go` is missing, it downloads `iroha_<version>_<os>_<arch>.tar.gz` from the latest GitHub Release of `Planckbaka/iroha-code` and installs the `iroha` binary into `~/.local/bin`.

There is no Homebrew tap. `brew tap Planckbaka/iroha-cli` does not install this project.

### Build from a clone

```bash
git clone https://github.com/Planckbaka/iroha-code.git
cd iroha-code
go build -o iroha ./cmd/iroha
./iroha -h
```

---

## What works today

### First launch

Config lives in `~/.iroha.json`. A missing file is an empty config. Invalid JSON exits. `iroha -h` lists flags without a config file.

With no saved provider and no API key, `iroha` opens the setup wizard and does not enter the TUI. There is no offline model and no `--provider simulate` flag.

The wizard offers `glm`, `openai`, `claude`, `deepseek`, `kimi`, and `siliconflow`. Priority is CLI flag, then environment variable, then the config file, then the wizard.

To open the welcome card without sending a prompt, pass a provider, any non-empty key, and a mode flag:

```bash
iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
```

A submitted task calls the provider. Use a real key when you want answers.

The welcome card (`RenderWelcomeCard`) is:

```
Iroha Code  terminal coding agent

  model  <model name>
  mode   <permission mode>

  Type a task, or use /help, /sessions, /permission
```

No GIF is stored in the repo. See [docs/media/README.md](docs/media/README.md).

### Flags

| Flag | Effect |
| --- | --- |
| `--provider` | `gemini`, `claude`, `openai`, `glm`, `deepseek`, `kimi`, `siliconflow` |
| `--model` | Model name, for example `gemini-2.5-flash` or `gpt-4o` |
| `--apikey` | API key. Overrides the environment variable and the config file |
| `--baseurl` | API base URL |
| `--api-format` | `openai` (default) or `anthropic` |
| `--config` | Run the setup wizard |
| `--resume` | Open the TUI session picker. Not valid with `--print` |
| `--last` | Resume the newest saved session. Works in the TUI and with `--print` |
| `--session <id>` | Resume that session id. With `--print`, a missing id exits |
| `--fork <id>` | Copy a saved session into a new id |
| `--yes`, `-y` | Start in **auto** mode |
| `--plan`, `-p` | Start in **plan** mode. This is not print mode |
| `--default`, `-d` | Start in **default** mode and skip the mode screen |
| `--print`, `-P` | Run one prompt with no TUI. The result is the only stdout. Status goes to stderr |
| `--output-format` | With `--print`: `text` (default) or `json` |
| `--version` | Print the build version and exit. `iroha version` does the same |
| trailing words | The prompt. Without `--print` it is sent inside the TUI. With no mode flag, the mode is **default** |

`--print` does not open the setup wizard. It needs a provider and API key from a flag, the environment, or `~/.iroha.json`. Tool calls that would ask in the TUI are denied. `--yes` is auto mode, and `-p` is read-only. `iroha -h` prints the JSON fields.

`--teammate` and `--socket` start an internal child process. They are not a user-facing team command.

### Version and update

`iroha version` and `iroha --version` print the build version. Release archives from GoReleaser embed the git tag, commit, and date through `-X` on `pkg/version`. A binary from `go build` or `go install` prints `dev`.

`iroha update` downloads the latest GitHub Release of `Planckbaka/iroha-code` for this OS and CPU. The archive name is `iroha_<version>_<os>_<arch>.tar.gz` (darwin/linux, amd64/arm64), the same pattern as [install.sh](install.sh). The command checks `checksums.txt` from that release, then replaces the current executable. `iroha update --check` prints the current and latest tags and does not download.

```bash
iroha version
iroha update --check
iroha update
```

`go install github.com/Planckbaka/iroha-code/cmd/iroha@latest` currently installs the latest tagged version, v0.1.0. Use `@main` for the features described on this page. There is no Windows archive in `.goreleaser.yml`.

### Providers

| Provider | Wizard | Default model | Environment variable |
| --- | --- | --- | --- |
| `glm` | yes | `glm-4` | `ZHIPU_API_KEY` |
| `openai` | yes | `gpt-4o` | `OPENAI_API_KEY` |
| `claude` | yes | `claude-sonnet-4-6` | `ANTHROPIC_API_KEY` |
| `deepseek` | yes | `deepseek-chat` | `DEEPSEEK_API_KEY` |
| `kimi` | yes | `kimi-k2.6` | `MOONSHOT_API_KEY` |
| `siliconflow` | yes | `deepseek-ai/DeepSeek-V3` | `SILICONFLOW_API_KEY` |
| `gemini` | no | none in the defaults table | pass `--apikey` |

`openai`, `glm`, `deepseek`, `kimi`, and `siliconflow` use a direct HTTP adapter. `--api-format anthropic` on those providers uses the Anthropic-style adapter when the provider supports that base URL.

`claude` and `gemini` call `genkit.Init` (Anthropic plugin and Google AI plugin). Gemini is only the `--provider gemini` flag. It is absent from the wizard and from `ProviderDefaults`. If you omit `--model` for an unknown provider name, the fallback defaults are GLM's (`glm-4` and `ZHIPU_API_KEY`). Pass `--provider gemini --model ... --apikey ...` together.

This repository does not configure an OpenTelemetry exporter and does not listen on port 4000. The `iroha` process does not run `genkit start`.

### Permission modes

Three modes are reachable from flags and from `/permission`:

| Mode | How to set it | What the checker does |
| --- | --- | --- |
| **default** | `--default`, `-d`, or `/permission default` | Built-in allow rules run without a prompt (`file_read`, `list_directory`, `search_grep`, `find_files`, `todo`, task tools, and the other rules in `permission.go`). Anything else asks. `shell_run` and `file_write` still show an AI review note, then wait for you. |
| **plan** | `--plan`, `-p`, or `/permission plan` | Denies `file_write`, `file_edit`, `shell_run`, `background_run`, and tool names that start with `mcp__`. Other tools follow allow rules or ask. |
| **auto** | `--yes`, `-y`, or `/permission auto` | Trusted and low-risk calls run without a prompt. That includes reads, `file_write`, `file_edit`, and shell commands the classifier treats as trusted (for example `git status`, `go test`). Medium and high risk still ask. When `shell_run` or `file_write` is on that ask path and the AI review marks it safe, auto mode skips the prompt. `file_write` and `file_edit` are low risk, so auto mode allows them before that review. |

On an ask, the card is **Y** allow once, **N** deny, **A** allow that tool name for the rest of the session, **E** edit the command, content, or path, **?** ask the model to explain. `d` toggles a diff when one is present.

With no mode flag and no trailing prompt, the first screen is **Select Agent Permission Mode**. It lists Plan, Default, AcceptEdits, Auto, and Bypass. Confirming a row passes the on-screen label through `modeToPermMode`. That function only maps `plan`, `plan mode (read-only)`, `auto`, and `auto mode (automated)`. Every label on the screen therefore sets **default**. Use a flag or `/permission plan|auto|default`.

`acceptEdits` and `bypassPermissions` exist as mode constants. `/permission` lowercases its argument, so those spellings are rejected. The mode screen cannot select them either.

Severe shell patterns (`sudo`, `rm -rf`, and the other deny rules) are denied before the mode check.

### Slash commands that run

| Command | What it does |
| --- | --- |
| `/help`, `/commands` | Print the help card. The card lists every name in the autocomplete menu, including names the handler does not run. |
| `/permission` | Open the mode screen |
| `/permission default\|plan\|auto` | Set that mode |
| `/model` | Show the provider, the session model, and example names for that provider |
| `/model <name>` | Switch the model for this session. The provider, API key, base URL, and API format stay as they are. `~/.iroha.json` is not rewritten |
| `/rules` | Print the in-memory allow/deny rules |
| `/stats` | Session id, model, mode, rounds, tokens, and a cost estimate |
| `/sessions` | Session picker. Saved sessions are JSON files in `~/.iroha/sessions/` |
| `/mcp` | List MCP servers already started |
| `/mcp reload` | Rediscover tools from those servers. It does not re-read `plugins.json` or newly installed plugin manifests |
| `/marketplace` | With no arguments, list marketplace entries installed for this user. `list`, `search`, `install`, and `uninstall` match the `iroha marketplace` subcommand |
| `/exit`, `/quit` | Leave the TUI |

`/help` mentions Ctrl+Y and Ctrl+D. The key handler implements Ctrl+C (abort the turn, or quit when idle) and PgUp/PgDn. It does not implement Ctrl+Y or Ctrl+D.

### Hooks

Hooks load at process start from `~/.iroha/hooks.json` and `./.iroha/hooks.json`. There is no working `/hooks` command. `Reload` exists in Go and is not called from the TUI.

A file looks like:

```json
{
  "hooks": {
    "SessionStart": [{ "command": "echo session-start" }],
    "PreToolUse": [{ "command": "cat >/dev/null", "matcher": "shell_run" }],
    "PostToolUse": [{ "command": "echo done >&2" }]
  }
}
```

`type` defaults to `command`. `http` and `llm-prompt` are also dispatched. For a command hook, exit 0 continues, exit 1 blocks, exit 2 appends stderr as a note. Other exit codes block. JSON on stdout is parsed as a structured decision.

The runner fires `SessionStart` when the runner is created, `PreToolUse` before a tool runs (a block skips the tool; a hook can also rewrite the tool input), and `PostToolUse` after it. The same loader also runs `UserPrompt`, `AgentResponse`, `SessionEnd`, `ToolError`, and `Compaction` when those moments happen.

### Memory, tasks, and skills

Memory files live in `~/.iroha/memory/` and `./.iroha/memory/` (YAML frontmatter, types `user`, `feedback`, `project`, `reference`). Matching entries are added to the system prompt. The model can call `memory_save`, `memory_list`, `memory_search`, `memory_update`, `memory_delete`, and `memory_dream`. `/memory` is not implemented.

`todo` is a session checklist. After three rounds without an update, the prompt adds a reminder to refresh it.

`task_create`, `task_update`, `task_list`, and `task_get` persist a task graph under `.tasks/`.

`SKILL.md` files under `~/.iroha/skills/<name>/` and `<project>/.iroha/skills/<name>/` are copied into the system prompt on each turn. `skill.json` manifests are not loaded (`LoadSkills` is never called). `/skill` is not implemented.

### Tools the model can call

Every tool goes through the permission check above. Registered names:

- Files and search: `file_read`, `file_write`, `file_edit`, `file_edit_batch`, `list_directory`, `search_grep`, `find_files`
- Shell: `shell_run`, `background_run`, `check_background`
- Plan and memory: `todo`, `memory_save`, `memory_list`, `memory_search`, `memory_update`, `memory_delete`, `memory_dream`, `task_create`, `task_update`, `task_list`, `task_get`
- Web: `web_fetch` (HTTP/HTTPS, private addresses blocked), `web_search` (DuckDuckGo HTML, or SearXNG when `web_search.searxng_url` is set in `~/.iroha.json`)
- Also registered, with no separate CLI screen: `schedule_create`, `schedule_list`, `schedule_delete`, `spawn_subagent`, `spawn_teammate`, `list_teammates`, `send_message`, `read_inbox`, `broadcast`, the `protocol_*` and `agent_*` tools, `worktree_create`, `worktree_list`, `worktree_status`, `worktree_enter`, `worktree_closeout`, `mcp_server_list`, `lsp_goto_definition`, `lsp_find_references`, `lsp_document_symbols`, `lsp_hover`, `lsp_diagnostics` (built-in server commands are `gopls`, `typescript-language-server`, `pyright-langserver`, and `rust-analyzer` when those binaries are on `PATH`; a non-empty `lsp_servers` list in `~/.iroha.json` is merged with those defaults), `agent_watch_ci`

`shell_run` and `background_run` call `WrapSandboxCommand` when that switch is on (it defaults to on). macOS uses `sandbox-exec` when it is on `PATH`. Linux uses `bwrap` when it is on `PATH`. If the helper is missing, the command runs without that wrapper and a warning is logged. There is no sandbox flag. File tools also reject path traversal outside the workspace.

### MCP plugins

On startup the agent reads `<project>/.iroha/plugins.json`. If the file is missing, it writes a default document that lists a GitHub MCP server (`npx -y @modelcontextprotocol/server-github`) with an empty `GITHUB_PERSONAL_ACCESS_TOKEN`, then tries to start each server. A server that fails to start is skipped. `/mcp` prints the ones that connected. Dynamic tools from those servers are added to the tool list. New entries in `plugins.json` are picked up on the next process start.

The same startup also reads `~/.iroha/plugins/<id>/plugin.json` and `<project>/.iroha/plugins/<id>/plugin.json`. `iroha marketplace install` writes plugins into those directories.

### Marketplace

`iroha marketplace` lists, searches, installs, and uninstalls skills and plugins. It does not open the TUI and does not need an API key. `iroha -h` prints the subcommands.

```bash
iroha marketplace list
iroha marketplace search <query> [--kind skill|plugin]
iroha marketplace install <id> [--scope user|project]
iroha marketplace uninstall <id> [--scope user|project]
iroha marketplace list --installed
```

In the TUI, `/marketplace` with no arguments lists entries installed for the user. `/marketplace install <id>` installs into the user directory.

The registry is chosen in this order: `--registry`, then `IROHA_MARKETPLACE_REGISTRY`, then the `registry` field in `~/.iroha/marketplace.json`, then

`https://raw.githubusercontent.com/Planckbaka/iroha-code/main/marketplace/registry.json`

That URL is `marketplace/registry.json` on `main`. The committed index lists `example-skill` and `example-plugin` from `marketplace/entries/`. It does not count downloads or rank entries.

Install paths:

- Skills go to `~/.iroha/skills/<id>/` (`user`) or `<project>/.iroha/skills/<id>/` (`project`). Each turn copies `SKILL.md` from those directories into the system prompt. Install checks `skill.json`. `LoadSkills` is still not called.
- Plugins go to `~/.iroha/plugins/<id>/plugin.json` or `<project>/.iroha/plugins/<id>/plugin.json`. The process loads those manifests on startup. `/mcp reload` does not rescan them.

Uninstall deletes a directory only when `<root>/.iroha/marketplace/installed.json` records it. A directory you created by hand is left in place.

File URLs in a remote registry must stay on the same origin as the registry document. Paths may not escape the entry directory.

```json
{"registry": "/path/to/registry.json"}
```

---

## Not in this binary yet

These names are unfinished or absent. `/help` and the slash menu still print some of them. Typing one replies `Unknown command`.

- A web UI, and a trace UI. Nothing in this repo exports OpenTelemetry or opens `localhost:4000`.
- Homebrew.
- An offline model.
- Slash commands that are listed and not handled: `/hooks`, `/memory`, `/prompt`, `/sections`, `/task`, `/team`, `/worktree`, `/bg`, `/skill`, `/trace`, `/resume`, `/doctor`, and also `/mode` and `/todo`. The deny message mentions `/mode plan`. The command that sets plan mode is `/permission plan`.
- Ctrl+Y and Ctrl+D. They are decoded from the terminal and then ignored.
- Selecting AcceptEdits or Bypass from the mode screen.
- Gemini in the setup wizard.
- `skill.json` trigger types. Only `SKILL.md` text is injected.
- A recorded TUI demo. `docs/media/tui-demo.gif` and `docs/media/tui-demo.webm` are reserved and not committed.

---

## Layout

```
cmd/iroha          flag parsing, config, TUI or headless launch, marketplace, version, update
pkg/agent          runner, permissions, hooks, memory, tools
pkg/llm            provider adapters (direct HTTP, Genkit for Claude and Gemini)
pkg/tui            terminal UI
pkg/config         ~/.iroha.json, the setup wizard, and example model names
pkg/version        build version string (ldflags)
pkg/update         GitHub Release self-update
pkg/marketplace    registry fetch, install, uninstall
marketplace/       registry.json and the example skill and plugin
```

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache 2.0. See [LICENSE](LICENSE).
