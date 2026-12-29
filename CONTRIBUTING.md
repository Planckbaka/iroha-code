# Contributing to iroha-code

感谢您有兴趣参与 **iroha-code**（命令名 `iroha`）的建设！这是一个由社区驱动的交互式 AI 智能体终端工具。本指南将帮助您快速搭建本地开发环境、了解项目架构，并规范地提交您的贡献。

---

## 🚀 快速上手本地开发

### 1. 开发环境要求
- **Go**: v1.26.1 或更高版本
- **Git**: 用于版本控制和组件拉取
- 一个支持完整 ANSI 转义序列和 Unicode 的现代终端（如 macOS Terminal, iTerm2, Alacritty, Windows Terminal 等）

### 2. 获取源码与依赖
```bash
git clone https://github.com/Planckbaka/iroha-code.git
cd iroha-code
go mod tidy
```

### 3. 本地编译与运行
- **本地编译**：
  ```bash
  go build -o iroha ./cmd/iroha
  ```
- **打开 TUI（没有离线模型）**：
  仓库里没有 `--provider simulate`。不带 API Key 运行会停在配置向导。只看界面、不提交任务时，可以传入任意非空 key：
  ```bash
  ./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
  ```
  `/help` 与 `/doctor` 在本地渲染。提交任务会请求对应提供商。
- **使用智谱 GLM API 调试**：
  ```bash
  export ZHIPU_API_KEY="your_api_key_here"
  ./iroha --provider glm
  ```

---

## 📂 项目模块结构

在开发前，请熟悉以下目录划分，以确保代码写在正确的位置：

- [`cmd/iroha/`](cmd/iroha): 应用程序的入口点（`main.go`），负责命令行 Flags 参数解析、配置优先级组合以及初始化启动。`go install` 得到的命令名是 `iroha`。
- [`pkg/config/`](pkg/config): 负责读取、更新和存储本地配置文件 `~/.iroha.json`，并包含命令行交互式配置向导（Wizard）。
- [`pkg/llm/`](pkg/llm): LLM 适配层，支持智谱 GLM-4 官方 API、OpenAI 兼容 API、Anthropic 与 Genkit 适配。
- [`pkg/agent/`](pkg/agent): 核心 Agent 运行时逻辑。包含工具注册、三级权限模式管理（Plan/Default/Auto）、AI 安全审查、跨会话长期记忆（Memory）、Durable Work Graph 任务规划等。
- [`pkg/tui/`](pkg/tui): 自绘的 TUI 终端交互系统（`pkg/tui/raw_input.go` 读取原始输入），使用 Lipgloss 做排版、Glamour 做 Markdown 渲染，`pkg/tui/renderer.go` 做差分重绘。

---

## 🛠️ TUI 调试技巧（重要）

当前 TUI 是自绘界面。`tui.RunApp`（`pkg/tui/app.go`）通过 `ReadRawKeys`（`pkg/tui/raw_input.go`）把 stdin 切到 raw mode，并用 `RawRenderer`（`pkg/tui/renderer.go`）在主屏幕上做差分重绘。**在 TUI 运行期间向 stdout 使用 `fmt.Println` 或 `println` 会打乱差分帧，导致界面错乱。**

仓库里没有 `tea.LogToFile`，也没有 `tui.NewModel`。交互入口是 `cmd/iroha/main.go` 调用的 `tui.RunApp`。`pkg/tui/model.go` 只保存斜杠命令列表。

### 推荐的调试方式：
1. **把调试信息写到文件**，不要写到 stdout：
   ```go
   f, err := os.OpenFile("debug.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
   if err == nil {
       defer f.Close()
       fmt.Fprintf(f, "debug: %v\n", value)
   }
   ```
2. **在另一个终端窗口实时监控日志**：
   ```bash
   tail -f debug.log
   ```
3. **跑 TUI 包测试**（不占用交互终端）：
   ```bash
   go test ./pkg/tui/...
   ```
4. 需要看一次完整提示结果、不进入 TUI 时，使用 `--print` / `-P`。

---

## 🧪 测试与代码规范

### 1. 运行单元测试
我们要求所有新增的核心逻辑和 Bug 修复都要有对应的单元测试覆盖。
- 运行全量测试：
  ```bash
  go test ./...
  ```
- 运行特定包的测试（如 `agent` 包）：
  ```bash
  go test ./pkg/agent/... -v
  ```

### 2. 代码 Lint 检查
项目根目录下已配置好 `.golangci.yml`。提交 Pull Request 前请确保代码通过静态检查：
```bash
# 安装 golangci-lint
go install github.com/golangci/lint/cmd/golangci-lint@latest

# 运行静态检查
golangci-lint run
```

---

## 🔀 提交贡献工作流

1. **Fork** 本仓库并从 `main` 分支拉出您的特性分支：
   ```bash
   git checkout -b feat/your-feature-name
   # 或修复 Bug 时：
   git checkout -b fix/issue-description
   ```
2. **编写代码**，确保：
   - 遵循现有的 Go 命名规范和代码风格。
   - 保留所有与修改无关的注释和 Docstring。
   - 添加必要的单元测试并确保测试全部通过。
3. **提交 Commit**：
   我们推荐使用语义化的提交日志（Semantic Commits）：
   - `feat: 增加对 xxx 模型的支持`
   - `fix: 修复 TUI 在小窗口下的换行截断问题`
   - `docs: 更新 README 中的命令表格`
4. **提交 Pull Request (PR)**：
   - 清晰地描述这个 PR 解决了什么问题，以及具体的修改方案。
   - **自动化合并**：本仓库支持且鼓励对已通过 CI 校验的高质量 PR 开启 **Automerge**。在提交或审核通过后，可以勾选或在命令行启用 PR 的自动合并。

再次感谢您的支持！如果您有任何疑问，欢迎在 GitHub 上提交 Issue 与我们讨论。
