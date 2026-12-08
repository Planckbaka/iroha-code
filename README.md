<p align="center">
  <img src="https://img.shields.io/badge/Genkit--powered-Go%20SDK-00ADD8?style=for-the-badge&logo=go" alt="Genkit Powered">
  <img src="https://img.shields.io/badge/TUI-Bubble%20Tea-FF75B5?style=for-the-badge&logo=terminal" alt="Bubble Tea TUI">
</p>

<h1 align="center">🍃 iroha code 🍃</h1>

<p align="center">
  <strong>An interactive, terminal-native AI Coding Agent CLI powered by Google Genkit & Charm TUI</strong>
  <br>
  <em>Designed for developers who love the terminal. Edit files, run shell commands, track tasks, and trace flows locally.</em>
</p>

<p align="center">
  <a href="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml">
    <img src="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go" alt="Go Version">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-Apache--2.0-blue" alt="License">
  </a>
  <a href="https://github.com/Planckbaka/iroha-code/pulls">
    <img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="PRs Welcome">
  </a>
</p>

<p align="center">
  <a href="./README_CN.md"><strong>🇨🇳 中文文档</strong></a>
</p>

---

## 🚀 Welcome to Iroha

**Iroha** (command `iroha`, module `github.com/Planckbaka/iroha-code`, repository [`iroha-code`](https://github.com/Planckbaka/iroha-code)) is a highly responsive, terminal-native interactive AI coding agent. By bridging **Google Genkit (Go SDK)** for backend LLM orchestration and **Charm's Bubble Tea TUI framework** for the user interface, Iroha provides developers with an intelligent copilot that operates directly in their local repository workspace.

Unlike traditional text-only CLI tools, Iroha features interactive human-in-the-loop approvals, full contextual memory, extensible Hook pipelines, and built-in SWE tools to inspect and modify codebase structures safely.

---

## ✨ Features

- **🍃 Google Genkit Core Engine** — Uses Genkit Go SDK under the hood for unified multi-provider routing (Gemini, Claude, OpenAI, DeepSeek, GLM, etc.) and fully structured parameter parsing.
- **📊 Real-time Trace Observability** — Built-in OpenTelemetry tracing. Run under the Genkit dev server to visual every step (prompt variables, tool calls, and model latencies) in the **Genkit Developer UI** at `localhost:4000`.
- **📟 Premium Bubble Tea TUI** — Terminal UI built with Charm stack (`Bubble Tea`, `Lipgloss`, and `Glamour`) featuring smooth styling, interactive selections, and markdown syntax rendering.
- **🛡️ Human-in-the-Loop Permissions** — Dynamic three-level safety model (`Default` / `Plan` / `Auto`) with interactive user confirmation for sensitive tool invocations (such as writing files or running shell tests).
- **🪝 Extensible Hook Pipelines** — Seamless hook hooks (`PreToolUse` / `PostToolUse` / `SessionStart`) to intercept, blocks, or auto-annotate agent decisions.
- **🧠 Cross-Session Long-term Memory** — Persistent local memory segmented into user preferences, feedback corrections, project facts, and external references that survive terminal restarts.
- **📝 Structured Task Checklist** — Dynamic session-level TODO checklist tracking with proactive nag reminders to prevent the agent from looping or losing track of its goals.

---

## 🛠️ Quick Start

### 1. Install with Go

Go 1.26 or newer. This is the install that works with no GitHub Release:

```bash
go install github.com/Planckbaka/iroha-code/cmd/iroha@latest
```

The binary name is `iroha`, taken from the `cmd/iroha` directory. `go install` puts it in `$(go env GOBIN)` or `$(go env GOPATH)/bin`.

`go install ...@latest` resolves the default branch. It works once this module path is on `main`.

### 2. Installer script

```bash
curl -fsSL https://raw.githubusercontent.com/Planckbaka/iroha-code/main/install.sh | sh
```

If `go` is on `PATH`, the script runs the same `go install` command. If `go` is missing, it downloads `iroha_<version>_<os>_<arch>.tar.gz` from the latest GitHub Release of `Planckbaka/iroha-code`. **No release is published yet**, so that download path stops with an error instead of guessing a tag. Use Go until the first tag exists. See [Releases](#releases).

No Homebrew tap is published. `brew tap Planckbaka/iroha-cli` is not a valid install.

### 3. Build from a clone

```bash
git clone https://github.com/Planckbaka/iroha-code.git
cd iroha-code
go build -o iroha ./cmd/iroha
./iroha -h
```

### 4. Configuration wizard

A missing `~/.iroha.json` is an empty config, not a fatal error. With no saved provider and no API key, `iroha` opens the setup wizard. It does not enter the TUI. A config file that is not valid JSON still exits. `iroha -h` lists flags without a config file.

```bash
iroha --provider gemini --model gemini-2.5-flash
iroha --config
```

> **Supported environment variables:**
> - Gemini: `GEMINI_API_KEY`
> - Claude: `ANTHROPIC_API_KEY`
> - OpenAI: `OPENAI_API_KEY`
> - Zhipu GLM: `ZHIPU_API_KEY`
> - DeepSeek: `DEEPSEEK_API_KEY`

### 5. Open the TUI

There is no offline model and no `--provider simulate` flag. `./iroha` with an empty key stays in the wizard.

To show the welcome screen without sending a prompt, pass a real provider name, any non-empty key, and a mode flag. `--default` skips the permission picker:

```bash
./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
```

With no mode flag, the first screen is **Select Agent Permission Mode**. Enter confirms the highlighted mode.

`/help`, `/permission`, `/sessions`, and `/doctor` render locally. A submitted task calls the provider. Use a real key when you want answers:

```bash
export OPENAI_API_KEY="..."
./iroha --provider openai --model gpt-4o-mini
```

The welcome card text (from `RenderWelcomeCard`, not a recording) is:

```
Iroha Code  terminal coding agent

  model  <model name>
  mode   <permission mode>

  Type a task, or use /help, /sessions, /permission
```

### 6. 30-second TUI demo

No GIF or WebM is in this repository. The reserved path is `docs/media/tui-demo.gif` (or `docs/media/tui-demo.webm`). Those files are not committed. See [docs/media/README.md](docs/media/README.md).

From a local `./iroha` build:

1. `./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default`
2. Read the welcome card (`Iroha Code`, model `gpt-4o-mini`, mode `default`).
3. Type `/help` and press Enter.
4. Type `/permission` and press Enter, then Esc.
5. Press Ctrl+C.

Record that with [VHS](https://github.com/charmbracelet/vhs) or asciinema and commit the file at the reserved path. Do not add a placeholder image that pretends to be the recording.

---

## 🔍 Observability & Local Tracing (Genkit Developer UI)

Thanks to the native Google Genkit engine, Iroha supports full telemetry out of the box.

To inspect, debug, and monitor how the AI agent thinks, calls tools, and parses files:

1. Export local dev environment variable:
   ```bash
   export GENKIT_ENV=dev
   ```
2. Start the agent CLI under the Genkit Dev Server hook:
   ```bash
   npx genkit start -- iroha
   ```
3. Open **`http://localhost:4000`** in your browser. You will see an interactive dashboard displaying full execution traces, latency timelines, and visual model invocation steps.

---

## 💻 Slash Commands

Inside the interactive chat TUI, prefix your line with `/` to run control commands:

| Command | Description |
|---------|-------------|
| `/mode <default\|plan\|auto>` | Switch active safety permission mode |
| `/rules` | View active path and tool authorization rules |
| `/hooks [reload]` | List current active Hook scripts or reload them |
| `/memory` | Inspect durable project memories and user preferences |
| `/sessions` | Switch between historical persistence sessions in a TUI selection list |
| `/exit` | Safely save memory state and exit |

---

## 🚦 Three-Level Permission Modes

To ensure sensitive operations (like executing shell commands or overwriting configuration files) are safe, Iroha features three execution modes:

- **🛡️ Default Mode**: Requests your explicit inline authorization (`y` to allow, `n` to reject, `a` to trust always for this tool) for all sensitive operations. Includes an offline AI review step (`🤖 ai-review`) verifying command safety beforehand.
- **📖 Plan Mode (Read-only)**: Restricts the agent to reading files, grep searching, and planning. Shell command execution and file modification tools are strictly blocked.
- **🚀 Auto Mode**: Automatically executes commands and writes files silently if the offline AI reviewer marks the operation as safe, minimizing human interruption.

---

## 📂 Architecture Overview

```
                        ┌────────────────────────┐
                        │       cmd/iroha        │  <-- CLI Config & Entry
                        └───────────┬────────────┘
                                    │
                        ┌───────────▼────────────┐
                        │       pkg/agent        │  <-- Runner, Memory, Hook, Task
                        └───────────┬────────────┘
                                    │
            ┌───────────────────────┼───────────────────────┐
            ▼                       ▼                       ▼
 ┌────────────────────┐   ┌────────────────────┐   ┌────────────────────┐
 │      pkg/llm       │   │      pkg/tui       │   │     pkg/config     │
 │ (Genkit Go SDK     │   │ (Bubble Tea Event, │   │ (Setup Wizard,     │
 │  Adapter &         │   │  Lipgloss Styles,  │   │  JSON Config)      │
 │  OTel Tracing)     │   │  Markdown Render)  │   │                    │
 └────────────────────┘   └────────────────────┘   └────────────────────┘
```

---

## 🤝 Contributing

We welcome contributions of all kinds! Please read our [Contributing Guide](CONTRIBUTING.md) to set up your local development environment.

We encourage enabling **automerge** on pull requests once continuous integration (CI) tests pass successfully to keep development swift and automated.

---

## Releases

[`.github/workflows/release.yml`](.github/workflows/release.yml) runs when a tag matching `v*` is pushed. It runs the test suite, then [GoReleaser](.goreleaser.yml) publishes `iroha_<version>_<os>_<arch>.tar.gz` for Linux and macOS (`amd64` and `arm64`). The archive contains a binary named `iroha`.

This repository has no GitHub Release yet. Tagging the old tree would publish module path `iroha`, which `go install` cannot fetch. Tag only after the module path `github.com/Planckbaka/iroha-code` is on `main`.

Publish `v0.1.0` from `main`:

1. Open <https://github.com/Planckbaka/iroha-code/releases/new>.
2. Set the tag to `v0.1.0`, target `main`, and choose **Create new tag on publish**.
3. Title the release `v0.1.0` and publish it.

Or from a checkout of `main`:

```bash
git switch main
git pull
git tag v0.1.0
git push origin v0.1.0
```

The tag push starts the Release workflow, which uploads the assets.

## 📄 License

This project is licensed under the Apache 2.0 License - see the [LICENSE](LICENSE) file for details.
