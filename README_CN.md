<p align="center">
  <img src="https://img.shields.io/badge/module-github.com%2FPlanckbaka%2Firoha--code-00ADD8?style=for-the-badge&logo=go" alt="Go module">
  <img src="https://img.shields.io/badge/command-iroha-FF75B5?style=for-the-badge&logo=terminal" alt="iroha command">
</p>

<h1 align="center">🍃 iroha code 🍃</h1>

<p align="center">
  <strong>终端里的 AI 编码智能体。命令名是 <code>iroha</code>。</strong>
  <br>
  <em>Go module 为 <code>github.com/Planckbaka/iroha-code</code>。交互式 TUI、人工确认、本地工具。</em>
</p>

<p align="center">
  <a href="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml">
    <img src="https://github.com/Planckbaka/iroha-code/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <a href="https://github.com/Planckbaka/iroha-code/releases/tag/v0.1.0">
    <img src="https://img.shields.io/badge/release-v0.1.0-blue" alt="v0.1.0">
  </a>
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go" alt="Go 版本">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/许可证-Apache--2.0-blue" alt="许可证">
  </a>
</p>

<p align="center">
  <a href="./README.md"><strong>English</strong></a>
</p>

---

**Iroha** 是在你启动它的仓库里工作的交互式终端智能体。发布的命令名是 `iroha`。Go module 路径是 `github.com/Planckbaka/iroha-code`。入口是 `cmd/iroha`。

界面是自绘终端 UI，使用 Charm 的 [lipgloss](https://github.com/charmbracelet/lipgloss) 与 [glamour](https://github.com/charmbracelet/glamour)，以及原始屏幕渲染。

本页只写当前 `iroha` 二进制实际会做的事。只出现在自动补全菜单里的斜杠命令，见 [当前二进制还没有的能力](#当前二进制还没有的能力)。

---

## 安装

需要 Go 1.26 或更高版本。二进制名来自目录 `cmd/iroha`。

```bash
go install github.com/Planckbaka/iroha-code/cmd/iroha@latest
```

> **版本说明：** `@latest`、`install.sh`（`PATH` 里有 `go` 时）和 v0.1.0 压缩包安装的都是 **v0.1.0**。该版本没有 `--print`、`iroha marketplace`、会话内 `/model <name>`、`iroha version` 和 `iroha update`。这些能力在 `main`（`@main`）上，直到下一个版本（`v0.2.0`）发布。从 `main` 构建：
>
> ```bash
> go install github.com/Planckbaka/iroha-code/cmd/iroha@main
> ```

`go install` 把 `iroha` 写到 `$(go env GOBIN)`；`GOBIN` 为空时写到 `$(go env GOPATH)/bin`。

### GitHub Release v0.1.0

发布页：<https://github.com/Planckbaka/iroha-code/releases/tag/v0.1.0>

每个压缩包里的二进制名都是 `iroha`。资源：

| 文件 | 平台 |
| --- | --- |
| [`iroha_0.1.0_darwin_amd64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_darwin_amd64.tar.gz) | macOS amd64 |
| [`iroha_0.1.0_darwin_arm64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_darwin_arm64.tar.gz) | macOS arm64 |
| [`iroha_0.1.0_linux_amd64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_linux_amd64.tar.gz) | Linux amd64 |
| [`iroha_0.1.0_linux_arm64.tar.gz`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/iroha_0.1.0_linux_arm64.tar.gz) | Linux arm64 |
| [`checksums.txt`](https://github.com/Planckbaka/iroha-code/releases/download/v0.1.0/checksums.txt) | SHA256 校验和 |

之后匹配 `v*` 的 tag 由 [`.github/workflows/release.yml`](.github/workflows/release.yml) 用 [GoReleaser](.goreleaser.yml) 构建。包名格式是 `iroha_<version>_<os>_<arch>.tar.gz`，平台为 darwin/linux，架构为 amd64/arm64。

### 安装脚本

```bash
curl -fsSL https://raw.githubusercontent.com/Planckbaka/iroha-code/main/install.sh | sh
```

`PATH` 里有 `go` 时，脚本执行上面的 `go install`。没有 `go` 时，脚本从 `Planckbaka/iroha-code` 的最新 GitHub Release 下载 `iroha_<version>_<os>_<arch>.tar.gz`，并把名为 `iroha` 的二进制装到 `~/.local/bin`。

没有 Homebrew tap。`brew tap Planckbaka/iroha-cli` 不能安装本项目。

### 从仓库编译

```bash
git clone https://github.com/Planckbaka/iroha-code.git
cd iroha-code
go build -o iroha ./cmd/iroha
./iroha -h
```

---

## 当前可用的能力

### 第一次启动

配置文件是 `~/.iroha.json`。文件不存在时按空配置处理。JSON 不合法会退出。`iroha -h` 不需要配置文件。

没有已保存的提供商、也没有 API Key 时，`iroha` 打开配置向导，不进入 TUI。没有离线模型，也没有 `--provider simulate`。

向导可选 `glm`、`openai`、`claude`、`deepseek`、`kimi`、`siliconflow`。优先级是命令行参数，然后是环境变量，然后是配置文件，最后是向导。

只看欢迎卡、不发送任务时，传入提供商、任意非空 key，以及一个模式参数：

```bash
iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
```

提交任务会请求提供商。需要回答时使用真实 key。

欢迎卡（`RenderWelcomeCard`）内容是：

```
Iroha Code  terminal coding agent

  model  <模型名>
  mode   <权限模式>

  Type a task, or use /help, /sessions, /permission
```

仓库里没有 GIF。见 [docs/media/README.md](docs/media/README.md)。

### 参数

| 参数 | 作用 |
| --- | --- |
| `--provider` | `gemini`、`claude`、`openai`、`glm`、`deepseek`、`kimi`、`siliconflow` |
| `--model` | 模型名，例如 `gemini-2.5-flash` 或 `gpt-4o` |
| `--apikey` | API Key。覆盖环境变量和配置文件 |
| `--baseurl` | API 基址 |
| `--api-format` | `openai`（默认）或 `anthropic` |
| `--config` | 打开配置向导 |
| `--resume` | 打开 TUI 会话选择器。不能和 `--print` 一起用 |
| `--last` | 恢复最近一次保存的会话。TUI 和 `--print` 都可以 |
| `--session <id>` | 恢复指定会话。在 `--print` 下，找不到该 id 会退出 |
| `--fork <id>` | 把已保存会话复制成新 id |
| `--yes`、`-y` | 以 **auto** 模式启动 |
| `--plan`、`-p` | 以 **plan** 模式启动。这不是打印模式 |
| `--default`、`-d` | 以 **default** 模式启动，并跳过模式选择屏 |
| `--print`、`-P` | 不进入 TUI，跑一条提示。结果是唯一的标准输出，状态走标准错误 |
| `--output-format` | 配合 `--print`：`text`（默认）或 `json` |
| `--version` | 打印构建版本后退出。`iroha version` 相同 |
| 末尾的词 | 提示内容。没有 `--print` 时在 TUI 里发送。没有模式参数时，模式是 **default** |

`--print` 不会打开配置向导。它需要通过参数、环境变量或 `~/.iroha.json` 提供提供商和 API Key。在 TUI 里会询问的工具调用会被拒绝。`--yes` 是 auto 模式，`-p` 是只读。`iroha -h` 会打印 JSON 字段。

`--teammate` 和 `--socket` 启动内部子进程，不是面向用户的团队命令。

### 版本与更新

`iroha version` 和 `iroha --version` 打印构建版本。GoReleaser 打的发布包通过 `-X` 把 git tag、提交和日期写进 `pkg/version`。`go build` 或 `go install` 得到的二进制打印 `dev`。

`iroha update` 下载 `Planckbaka/iroha-code` 最新 GitHub Release 里当前系统和 CPU 的包。包名是 `iroha_<version>_<os>_<arch>.tar.gz`（darwin/linux，amd64/arm64），和 [install.sh](install.sh) 相同。命令核对这次发布里的 `checksums.txt`，然后替换当前可执行文件。`iroha update --check` 只打印当前版本和最新 tag，不下载。

```bash
iroha version
iroha update --check
iroha update
```

`go install github.com/Planckbaka/iroha-code/cmd/iroha@latest` 目前安装的是最新 tag v0.1.0。要使用本页描述的能力，请改用 `@main`。`.goreleaser.yml` 没有 Windows 包。

### 提供商

| 提供商 | 向导 | 默认模型 | 环境变量 |
| --- | --- | --- | --- |
| `glm` | 有 | `glm-4` | `ZHIPU_API_KEY` |
| `openai` | 有 | `gpt-4o` | `OPENAI_API_KEY` |
| `claude` | 有 | `claude-sonnet-4-6` | `ANTHROPIC_API_KEY` |
| `deepseek` | 有 | `deepseek-chat` | `DEEPSEEK_API_KEY` |
| `kimi` | 有 | `kimi-k2.6` | `MOONSHOT_API_KEY` |
| `siliconflow` | 有 | `deepseek-ai/DeepSeek-V3` | `SILICONFLOW_API_KEY` |
| `gemini` | 无 | 默认表里没有 | 请传 `--apikey` |

`openai`、`glm`、`deepseek`、`kimi`、`siliconflow` 走直接 HTTP 适配器。这些提供商上的 `--api-format anthropic` 在该提供商支持对应基址时使用 Anthropic 风格适配器。

`claude` 和 `gemini` 会调用 `genkit.Init`（Anthropic 插件与 Google AI 插件）。Gemini 只存在于 `--provider gemini`。向导和 `ProviderDefaults` 里都没有它。未知提供商省略 `--model` 时，回退默认值是 GLM 的（`glm-4` 和 `ZHIPU_API_KEY`）。请同时传入 `--provider gemini --model ... --apikey ...`。

本仓库没有配置 OpenTelemetry 导出，也不会监听 4000 端口。`iroha` 进程不会执行 `genkit start`。

### 权限模式

可以从参数和 `/permission` 设置的三种模式：

| 模式 | 如何设置 | 检查器的行为 |
| --- | --- | --- |
| **default** | `--default`、`-d` 或 `/permission default` | 内置 allow 规则不询问直接执行（`file_read`、`list_directory`、`search_grep`、`find_files`、`todo`、任务工具，以及 `permission.go` 里的其他 allow 规则）。其余操作会询问。`shell_run` 和 `file_write` 会先显示 AI 审查说明，然后等待你确认。 |
| **plan** | `--plan`、`-p` 或 `/permission plan` | 拒绝 `file_write`、`file_edit`、`shell_run`、`background_run`，以及名字以 `mcp__` 开头的工具。其他工具按 allow 规则执行或询问。 |
| **auto** | `--yes`、`-y` 或 `/permission auto` | 可信和低风险调用不询问。包括读取、`file_write`、`file_edit`，以及分类器视为可信的 shell（例如 `git status`、`go test`）。中风险和高风险仍会询问。`shell_run` 或 `file_write` 走到这条询问路径、且 AI 审查判定安全时，auto 模式会跳过询问。`file_write` 和 `file_edit` 属于低风险，auto 模式在审查之前就会放行。 |

询问时的选项是：**Y** 允许这一次，**N** 拒绝，**A** 在本次会话内允许该工具名，**E** 编辑命令、内容或路径，**?** 让模型解释。有 diff 时按 `d` 切换显示。

没有模式参数、也没有末尾提示词时，第一屏是 **Select Agent Permission Mode**。它列出 Plan、Default、AcceptEdits、Auto、Bypass。确认某一行时，屏幕上的标签会传给 `modeToPermMode`。该函数只识别 `plan`、`plan mode (read-only)`、`auto`、`auto mode (automated)`。因此屏幕上的每个标签最终都会设成 **default**。请使用参数或 `/permission plan|auto|default`。

`acceptEdits` 和 `bypassPermissions` 是模式常量。`/permission` 会把参数转成小写，这两种写法会被拒绝。模式选择屏也不能选中它们。

严重的 shell 模式（`sudo`、`rm -rf`，以及其他 deny 规则）在模式判断之前就会被拒绝。

### 实际会执行的斜杠命令

| 命令 | 作用 |
| --- | --- |
| `/help`、`/commands` | 打印帮助卡。帮助卡列出自动补全菜单里的全部名字，包括处理器并不执行的名字。 |
| `/permission` | 打开模式选择屏 |
| `/permission default\|plan\|auto` | 设置对应模式 |
| `/model` | 显示提供商、当前会话模型和该提供商的示例模型名 |
| `/model <name>` | 只切换当前会话的模型。提供商、API Key、基址和 API 格式保持不变。不改写 `~/.iroha.json` |
| `/rules` | 打印内存中的 allow/deny 规则 |
| `/stats` | 会话 id、模型、模式、轮次、token 和费用估算 |
| `/sessions` | 会话选择器。已保存会话是 `~/.iroha/sessions/` 里的 JSON 文件 |
| `/mcp` | 列出已经启动的 MCP 服务器 |
| `/mcp reload` | 从这些服务器重新发现工具。不会重新读取 `plugins.json`，也不会重新扫描新安装的插件清单 |
| `/marketplace` | 不带参数时列出当前用户已安装的市场条目。`list`、`search`、`install`、`uninstall` 与 `iroha marketplace` 子命令相同 |
| `/exit`、`/quit` | 离开 TUI |

`/help` 提到 Ctrl+Y 和 Ctrl+D。按键处理实现了 Ctrl+C（中止当前轮，空闲时退出）以及 PgUp/PgDn。没有实现 Ctrl+Y 和 Ctrl+D。

### Hooks

进程启动时从 `~/.iroha/hooks.json` 和 `./.iroha/hooks.json` 加载。没有可用的 `/hooks` 命令。Go 里有 `Reload`，TUI 不会调用它。

文件示例：

```json
{
  "hooks": {
    "SessionStart": [{ "command": "echo session-start" }],
    "PreToolUse": [{ "command": "cat >/dev/null", "matcher": "shell_run" }],
    "PostToolUse": [{ "command": "echo done >&2" }]
  }
}
```

`type` 默认是 `command`。`http` 和 `llm-prompt` 也会被分发。命令 hook 的退出码：0 继续，1 阻断，2 把 stderr 附加为注释。其他退出码也会阻断。stdout 上的 JSON 会按结构化决定解析。

Runner 创建时触发 `SessionStart`。工具执行前触发 `PreToolUse`（阻断则跳过该工具；hook 也可以改写工具输入）。工具执行后触发 `PostToolUse`。同一套加载逻辑在对应时机还会运行 `UserPrompt`、`AgentResponse`、`SessionEnd`、`ToolError` 和 `Compaction`。

### 记忆、任务和 skills

记忆文件在 `~/.iroha/memory/` 和 `./.iroha/memory/`（YAML frontmatter，类型为 `user`、`feedback`、`project`、`reference`）。匹配的条目会写进系统提示。模型可以调用 `memory_save`、`memory_list`、`memory_search`、`memory_update`、`memory_delete`、`memory_dream`。`/memory` 没有实现。

`todo` 是会话级清单。连续三轮没有更新时，提示里会加上提醒。

`task_create`、`task_update`、`task_list`、`task_get` 把任务图写在 `.tasks/`。

`~/.iroha/skills/<name>/` 和 `<项目>/.iroha/skills/<name>/` 下的 `SKILL.md` 会在每一轮复制进系统提示。`skill.json` 清单不会被加载（`LoadSkills` 从未被调用）。`/skill` 没有实现。

### 模型可以调用的工具

每个工具都经过上面的权限检查。已注册的名字：

- 文件与搜索：`file_read`、`file_write`、`file_edit`、`file_edit_batch`、`list_directory`、`search_grep`、`find_files`
- Shell：`shell_run`、`background_run`、`check_background`
- 计划与记忆：`todo`、`memory_save`、`memory_list`、`memory_search`、`memory_update`、`memory_delete`、`memory_dream`、`task_create`、`task_update`、`task_list`、`task_get`
- Web：`web_fetch`（HTTP/HTTPS，拦截私有地址）、`web_search`（默认抓取 DuckDuckGo HTML；`~/.iroha.json` 里设置了 `web_search.searxng_url` 时改用 SearXNG）
- 同样已注册、但没有单独的 CLI 界面：`schedule_create`、`schedule_list`、`schedule_delete`、`spawn_subagent`、`spawn_teammate`、`list_teammates`、`send_message`、`read_inbox`、`broadcast`、`protocol_*` 与 `agent_*` 工具、`worktree_create`、`worktree_list`、`worktree_status`、`worktree_enter`、`worktree_closeout`、`mcp_server_list`、`lsp_goto_definition`、`lsp_find_references`、`lsp_document_symbols`、`lsp_hover`、`lsp_diagnostics`（内置服务器命令是 `gopls`、`typescript-language-server`、`pyright-langserver`、`rust-analyzer`，需要这些二进制在 `PATH` 上；`~/.iroha.json` 里非空的 `lsp_servers` 会与这些默认值合并）、`agent_watch_ci`

`shell_run` 和 `background_run` 在开关打开时调用 `WrapSandboxCommand`（默认打开）。macOS 在 `PATH` 里有 `sandbox-exec` 时使用它。Linux 在 `PATH` 里有 `bwrap` 时使用它。助手程序不存在时，命令不加这层包装并写一条警告日志。没有 sandbox 参数。文件工具也会拒绝跑出工作区的路径穿越。

### MCP 插件

启动时读取 `<项目>/.iroha/plugins.json`。文件不存在时，会写入一份默认配置：一个 GitHub MCP 服务器（`npx -y @modelcontextprotocol/server-github`），`GITHUB_PERSONAL_ACCESS_TOKEN` 为空，然后尝试启动每个服务器。启动失败的服务器会被跳过。`/mcp` 打印已经连上的服务器。这些服务器发现的动态工具会加入工具列表。`plugins.json` 里的新条目要等下一次进程启动才会加载。

同一启动过程还会读取 `~/.iroha/plugins/<id>/plugin.json` 和 `<项目>/.iroha/plugins/<id>/plugin.json`。`iroha marketplace install` 把插件写到这些目录。

### 市场

`iroha marketplace` 用来列出、搜索、安装和卸载技能与插件。它不打开 TUI，也不需要 API key。`iroha -h` 会打印这些子命令。

```bash
iroha marketplace list
iroha marketplace search <query> [--kind skill|plugin]
iroha marketplace install <id> [--scope user|project]
iroha marketplace uninstall <id> [--scope user|project]
iroha marketplace list --installed
```

TUI 里不带参数的 `/marketplace` 列出当前用户已安装的条目。`/marketplace install <id>` 安装到用户目录。

注册表按这个顺序选择：`--registry`，然后 `IROHA_MARKETPLACE_REGISTRY`，然后 `~/.iroha/marketplace.json` 里的 `registry` 字段，最后是

`https://raw.githubusercontent.com/Planckbaka/iroha-code/main/marketplace/registry.json`

这个 URL 就是 `main` 分支上的 `marketplace/registry.json`。仓库里的索引包含 `marketplace/entries/` 下的 `example-skill` 和 `example-plugin`。它不统计下载量，也不给条目排名。

安装位置：

- 技能写到 `~/.iroha/skills/<id>/`（`user`）或 `<项目>/.iroha/skills/<id>/`（`project`）。每一轮系统提示会读这些目录里的 `SKILL.md`。安装时会检查 `skill.json`。`LoadSkills` 仍然不会被调用。
- 插件写到 `~/.iroha/plugins/<id>/plugin.json` 或 `<项目>/.iroha/plugins/<id>/plugin.json`。进程启动时加载这些清单。`/mcp reload` 不会重新扫描它们。

卸载只删除 `<根>/.iroha/marketplace/installed.json` 里记录的目录。手工放进去的目录会留下来。

远程注册表里的文件 URL 必须和注册表文档同一个源。路径不能逃出条目目录。

```json
{"registry": "/path/to/registry.json"}
```

---

## 当前二进制还没有的能力

下面这些名字尚未完成，或根本不存在。`/help` 和斜杠菜单仍会打印其中一部分。输入它们会得到 `Unknown command`。

- Web UI，以及追踪 UI。本仓库没有导出 OpenTelemetry，也不会打开 `localhost:4000`。
- Homebrew。
- 离线模型。
- 列出来但没有处理函数的斜杠命令：`/hooks`、`/memory`、`/prompt`、`/sections`、`/task`、`/team`、`/worktree`、`/bg`、`/skill`、`/trace`、`/resume`、`/doctor`，以及 `/mode` 和 `/todo`。拒绝提示里写的是 `/mode plan`。真正能设置 plan 模式的命令是 `/permission plan`。
- Ctrl+Y 和 Ctrl+D。终端输入会被解码，然后被忽略。
- 从模式选择屏选中 AcceptEdits 或 Bypass。
- 配置向导里的 Gemini。
- `skill.json` 的触发类型。只有 `SKILL.md` 的正文会被注入。
- 录好的 TUI 演示。`docs/media/tui-demo.gif` 和 `docs/media/tui-demo.webm` 只是预留路径，没有提交。

---

## 目录

```
cmd/iroha          参数解析、配置、启动 TUI 或 headless、marketplace、version、update
pkg/agent          runner、权限、hooks、记忆、工具
pkg/llm            提供商适配器（直接 HTTP；Claude 与 Gemini 走 Genkit）
pkg/tui            终端 UI
pkg/config         ~/.iroha.json、配置向导，以及示例模型名
pkg/version        构建版本字符串（ldflags）
pkg/update         从 GitHub Release 自更新
pkg/marketplace    注册表读取、安装、卸载
marketplace/       registry.json 以及示例技能和插件
```

---

## 参与贡献

见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

Apache 2.0。见 [LICENSE](LICENSE)。
