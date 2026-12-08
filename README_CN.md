<p align="center">
  <img src="https://img.shields.io/badge/Genkit--powered-Go%20SDK-00ADD8?style=for-the-badge&logo=go" alt="Genkit Powered">
  <img src="https://img.shields.io/badge/TUI-Bubble%20Tea-FF75B5?style=for-the-badge&logo=terminal" alt="Bubble Tea TUI">
</p>

<h1 align="center">🍃 iroha code 🍃</h1>

<p align="center">
  <strong>基于 Google Genkit 与 Charm TUI 构建的终端原生交互式 AI 智能体 (Agent) 命令行工具</strong>
  <br>
  <em>专为极客与终端爱好者设计。编辑文件、运行 Shell 命令、跟踪规划进度、本地流式追踪分析。</em>
</p>

<p align="center">
  <a href="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml">
    <img src="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go" alt="Go 版本">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/许可证-Apache--2.0-blue" alt="许可证">
  </a>
  <a href="https://github.com/Planckbaka/iroha-code/pulls">
    <img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg" alt="PRs Welcome">
  </a>
</p>

<p align="center">
  <a href="./README.md"><strong>🇺🇸 English Documentation</strong></a>
</p>

---

## 🚀 欢迎使用 Iroha

**Iroha**（命令名为 `iroha`，Go module 为 `github.com/Planckbaka/iroha-code`，GitHub 仓库名为 [`iroha-code`](https://github.com/Planckbaka/iroha-code)）是一个响应极快、终端原生的交互式 AI 编码智能体（Coding Agent）。项目底层由 **Google Genkit (Go SDK)** 提供大模型调度与链路流式追踪支持，上层基于 **Charm Bubble Tea 终端 UI 框架** 构建精美的人机交互界面，旨在为您提供位于本地代码仓库的高效智能编程副驾驶。

与传统的纯文本 CLI 相比，Iroha 具备人性化的人机确认机制（Human-in-the-Loop）、完备的上下文持久化记忆、可扩展的 Hook 管线以及内置的流式软件工程工具集，能在保障安全的前提下帮助您敏捷重构代码。

---

## ✨ 功能特性

- **🍃 Google Genkit 核心驱动** — 采用 Genkit Go SDK 整合各大提供商模型（Gemini、Claude、OpenAI、DeepSeek、智谱 GLM 等），提供高强度的参数规范化与插件化模型路由。
- **📊 实时流式链路追踪 (Observability)** — 零额外开销整合 OpenTelemetry 标准。通过 Genkit 调试服务启动，即可在本地 **Genkit Developer UI**（`localhost:4000`）中清晰审查 prompt 拼装、工具调用参数以及模型延迟明细。
- **📟 精美 Bubble Tea 终端 UI** — 基于 Charm 栈构建的流式 UI，支持 HSL 渐变配色、终端尺寸自适应、交互式列表选择器以及 Markdown 语法高亮渲染。
- **🛡️ 人机确认权限机制** — 内置三级安全执行模式（`默认` / `规划` / `自动`）。任何敏感工具调用（如写入文件或执行 shell 命令）前均会请求用户进行行内交互式授权，并包含本地 AI 自动审查保护。
- **🪝 可扩展的 Hook 管线** — 拥有完整的 Hook 系统（`PreToolUse` / `PostToolUse` / `SessionStart`），允许您通过本地脚本动态阻断、注入或修改智能体的执行流。
- **🧠 跨会话长期记忆** — 分层设计长期文件记忆（用户偏好、更正反馈、项目事实、外部引用），实现“即使关闭终端，记忆依然保留”。
- **📝 结构化任务规划 (TODO)** — 会话级任务列表，配合强制任务打卡提醒（Nag Reminder），彻底杜绝智能体在漫长且复杂的修改步骤中“迷路”或产生死循环。

---

## 🛠️ 快速开始

### 1. 使用 Go 安装

需要 Go 1.26 或更高版本。这条路径不依赖 GitHub Release：

```bash
go install github.com/Planckbaka/iroha-code/cmd/iroha@latest
```

二进制名是 `iroha`（来自目录 `cmd/iroha`）。`go install` 会把它放到 `$(go env GOBIN)` 或 `$(go env GOPATH)/bin`。`@latest` 解析默认分支，因此 module 路径进入 `main` 之后即可使用。

### 2. 安装脚本

```bash
curl -fsSL https://raw.githubusercontent.com/Planckbaka/iroha-code/main/install.sh | sh
```

PATH 里有 `go` 时，脚本执行同一条 `go install`。没有 `go` 时，脚本会下载 `Planckbaka/iroha-code` 最新 Release 里的 `iroha_<version>_<os>_<arch>.tar.gz`。**目前还没有任何 Release**，所以这条下载会直接报错，不会猜测版本号。在打上第一个 tag 之前，请使用 Go。详见 [发布版本](#发布版本)。

没有已发布的 Homebrew tap。`brew tap Planckbaka/iroha-cli` 不能用来安装。

### 3. 从仓库编译

```bash
git clone https://github.com/Planckbaka/iroha-code.git
cd iroha-code
go build -o iroha ./cmd/iroha
./iroha -h
```

### 4. 配置向导

缺少 `~/.iroha.json` 时按空配置处理，不会直接退出。没有已保存的提供商、也没有 API Key 时，`iroha` 会打开配置向导，不会进入 TUI。配置文件不是合法 JSON 时仍会退出。`iroha -h` 不需要配置文件。

```bash
iroha --provider gemini --model gemini-2.5-flash
iroha --config
```

> **支持的环境变量：**
> - Gemini: `GEMINI_API_KEY`
> - Claude: `ANTHROPIC_API_KEY`
> - OpenAI: `OPENAI_API_KEY`
> - 智谱 GLM-4: `ZHIPU_API_KEY`
> - DeepSeek: `DEEPSEEK_API_KEY`

### 5. 打开 TUI

当前没有离线模型，也没有 `--provider simulate`。不带 Key 直接运行 `./iroha` 会停在配置向导。

只想看到欢迎界面、先不发送任务时，传入真实的提供商名称、任意非空 key，以及模式参数。`--default` 会跳过权限选择屏：

```bash
./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
```

不带模式参数时，第一屏是 **Select Agent Permission Mode**。回车确认高亮的模式。

`/help`、`/permission`、`/sessions`、`/doctor` 在本地渲染。提交任务会请求对应提供商。需要真实回答时使用真实 key：

```bash
export OPENAI_API_KEY="..."
./iroha --provider openai --model gpt-4o-mini
```

欢迎卡片的文字（来自 `RenderWelcomeCard`，不是录屏）是：

```
Iroha Code  terminal coding agent

  model  <model name>
  mode   <permission mode>

  Type a task, or use /help, /sessions, /permission
```

### 6. 30 秒 TUI 演示

仓库里没有 GIF 或 WebM。预留路径是 `docs/media/tui-demo.gif`（或 `docs/media/tui-demo.webm`），这两个文件都还没有提交。说明见 [docs/media/README.md](docs/media/README.md)。

用本地编译的 `./iroha`：

1. `./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default`
2. 看欢迎卡片。
3. 输入 `/help` 并回车。
4. 输入 `/permission` 并回车，然后按 Esc。
5. 按 Ctrl+C。

之后可以用 [VHS](https://github.com/charmbracelet/vhs) 或 asciinema 录制，并把文件提交到预留路径。不要放一张假装是录屏的占位图。

---

## 🔍 链路追踪与可视化调试 (Genkit Developer UI)

得益于 Google Genkit 原生引擎支持，Iroha 拥有卓越的 Telemetry 链路追踪能力。

若要在本地直观洞察 AI 智能体的思维链、上下文检索与工具执行流：

1. 导出本地开发环境变量：
   ```bash
   export GENKIT_ENV=dev
   ```
2. 在 Genkit Dev 服务挂载下启动 Agent 客户端：
   ```bash
   npx genkit start -- iroha
   ```
3. 在浏览器中打开 **`http://localhost:4000`**。您将看到一个实时渲染的流式可观测仪表盘，展示每一步 tool_call、耗时甘特图及完整的历史 Trace 数据。

---

## 💻 斜杠命令

在 TUI 聊天输入框内，以 `/` 开头运行控制指令：

| 斜杠命令 | 功能说明 |
|---------|---------|
| `/mode <default\|plan\|auto>` | 动态切换安全权限执行模式 |
| `/rules` | 打印并审查当前已授权或拦截的路径/工具安全规则 |
| `/hooks [reload]` | 查看当前活动的 Hook 脚本，或即时重新加载 Hook 配置 |
| `/memory` | 查看持久化项目记忆、更正事实及用户偏好 |
| `/sessions` | 打开历史会话交互式选择器，无缝载入或分支（Fork）历史上下文 |
| `/exit` | 安全保存持久化记忆与 Session 状态并退出程序 |

---

## 🚦 三级权限执行模式

为了确保系统级敏感操作（如运行随机 shell 代码、重构核心包配置文件）的绝对安全，Iroha 划分了三种模式：

- **🛡️ 默认模式 (Default)**：对所有写文件、读目录、运行 shell 工具的操作，前置进行行内用户确认（输入 `y` 授权，`n` 拒绝，`a` 设为该会话此工具的白名单规则）。在确认前会前置运行 `🤖 ai-review` 离线代码安全评估。
- **📖 规划模式 (Plan)**：严格只读模式。Agent 只能读取文件、检索 grep、进行逻辑演算，所有涉及修改或执行的工具调用都会被底层安全熔断直接拒绝。
- **🚀 自动模式 (Auto)**：高吞吐量无人值守模式。若离线安全评估系统将该命令标记为“100% 安全”，Agent 将自动静默执行，最大限度减少人机打扰。

---

## 📂 架构简图

```
                        ┌────────────────────────┐
                        │       cmd/iroha        │  <-- CLI 配置与程序入口
                        └───────────┬────────────┘
                                    │
                        ┌───────────▼────────────┐
                        │       pkg/agent        │  <-- 运行器、记忆层、Hook、任务规划
                        └───────────┬────────────┘
                                    │
            ┌───────────────────────┼───────────────────────┐
            ▼                       ▼                       ▼
 ┌────────────────────┐   ┌────────────────────┐   ┌────────────────────┐
 │      pkg/llm       │   │      pkg/tui       │   │     pkg/config     │
 │ (Genkit Go SDK     │   │ (Bubble Tea 事件环、│   │ (向导生成器、      │
 │  适配层 & 链路追踪) │   │  Lipgloss 配色渲染、│   │  JSON 读写器)       │
 └────────────────────┘   │  Markdown 解析渲染) │   └────────────────────┘
                          └────────────────────┘
```

---

## 🤝 参与贡献

我们极其欢迎任何形式的 Pull Request 与 Issue！请通读我们的 [贡献指南 (CONTRIBUTING.md)](CONTRIBUTING.md) 以快速搭建您的本地 TUI 调试与测试环境。

本仓库支持并在 CI 单元测试通过后鼓励使用 **Automerge (自动合并)**，以保证项目敏捷的开源迭代节奏。

---

## 发布版本

[`.github/workflows/release.yml`](.github/workflows/release.yml) 在推送匹配 `v*` 的 tag 时运行。它会先跑测试，再由 [GoReleaser](.goreleaser.yml) 发布 Linux 与 macOS（`amd64` 与 `arm64`）的 `iroha_<version>_<os>_<arch>.tar.gz`。压缩包里的二进制名是 `iroha`。

这个仓库目前没有 GitHub Release。请等 module 路径 `github.com/Planckbaka/iroha-code` 进入 `main` 之后再打 tag。旧树上的 module 路径是 `iroha`，`go install` 拉不下来。

在 `main` 上发布 `v0.1.0`：

1. 打开 <https://github.com/Planckbaka/iroha-code/releases/new>。
2. Tag 填 `v0.1.0`，目标分支选 `main`，并选择 **Create new tag on publish**。
3. 标题写 `v0.1.0`，然后发布。

或者在 `main` 的检出目录里：

```bash
git switch main
git pull
git tag v0.1.0
git push origin v0.1.0
```

推送 tag 会启动 Release workflow，并由它上传构建产物。

## 📄 开源许可证

本项目基于 Apache 2.0 开源许可证发布 - 详情参见 [LICENSE](LICENSE) 文件。
