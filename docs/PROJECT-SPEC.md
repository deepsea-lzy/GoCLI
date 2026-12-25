# 项目规格说明（PROJECT-SPEC）

## 1. 项目定位

**GoCLI** 是一个运行在终端中的 AI 编程助手，基于 Go（1.25+）与 Charmbracelet Bubble Tea 生态构建，面向需要在本地代码库中进行交互式代码理解、编辑、命令执行、多代理协作与工具扩展的开发者。

## 2. 产品目标

- **终端原生体验**：单二进制分发，低启动延迟，支持流式输出、Markdown 渲染、交互式弹窗（权限确认、提问选择、会话恢复、检查点回退）。
- **多模型可插拔**：统一抽象支持 `anthropic`、`openai`、`openai-compat` 三种协议，可配置多个 Provider。
- **安全可控的执行**：提供多级权限模式、路径沙箱和危险命令检测，兼顾效率与安全。
- **可扩展的代理生态**：内置子代理、Markdown 技能（Skills）、生命周期钩子（Hooks）、MCP 协议客户端、持久化记忆与团队协作能力。
- **长会话可靠性**：自动管理上下文窗口、工具结果裁剪/溢出与历史压缩，支持会话持久化与检查点回退（rewind）。

## 3. 核心功能范围

### 3.1 LLM 与会话引擎
- 支持 Anthropic、OpenAI、OpenAI 兼容接口的流式调用与思考模式（`thinking`）。
- 支持模型上下文窗口自动探测/匹配与手动覆盖（`context_window`、`max_output_tokens`）。
- 支持会话持久化、`/resume` 恢复历史会话、`/rewind` 回退到检查点（含文件历史恢复）。
- 支持自动与手动（`/compact`）上下文压缩及恢复机制。

### 3.2 内置工具集与权限控制
- 工具分类：`read`（只读）、`write`（写入/修改）、`command`（命令执行）。
- 基础工具：文件读写（`read_file`、`write_file`、`edit_file`）、Shell 执行（`bash`）、路径搜索（`glob`）、内容搜索（`grep`）、向用户提问（`ask_user`）。
- 高级工具：计划模式退出（`exit_plan_mode`）、工作区隔离（`enter_worktree` / `exit_worktree`）、任务列表管理（`TaskCreate` / `TaskGet` / `TaskList` / `TaskUpdate`）、工具检索（`ToolSearch`）、技能加载与安装、子代理调度（`Agent`）、团队协作（`TeamCreate` / `TeamDelete` / `SendMessage`）。
- 权限模式：`default`、`acceptEdits`、`plan`、`bypassPermissions`（TUI 内可通过 `Shift+Tab` 切换或 `/permission mode` 设置）。
- 安全防护：`PathSandbox`（限制允许访问的根目录）与 `DetectDangerous`（拦截 `rm -rf /`、`mkfs`、`git push --force`、`git reset --hard`、`curl | sh` 等高危命令）。

### 3.3 多代理与团队协作
- **子代理（Subagents）**：支持内置定义与自定义代理文件（YAML frontmatter + System Prompt），支持工具白/黑名单、独立模型、最大轮数、权限模式、记忆作用域和 `worktree` 隔离。
- **团队协作（Teams）**：Leader 协调模式，默认 `in-process` 后端，成员通过文件邮箱（`FileMailBox`）通信与 `SendMessage` 唤醒，并支持 `cmd/gocli/teammate.go` 队友子进程入口。
  - **in-process（默认）**：队友以 goroutine 运行在当前进程，共享工具注册表与实时事件流；Windows / Linux / macOS 均可用，不依赖外部终端复用器。
  - **tmux / iTerm2（可选）**：代码保留多窗口子进程后端（`--teammate`）；`tmux` 依赖类 Unix 环境中的 tmux，iTerm2 依赖 macOS `osascript`，Windows 原生构建默认且仅使用 `in-process`。

### 3.4 扩展机制
- **技能系统（Skills）**：内置 `backend-interview`、`commit`、`test` 三个技能（通过 `go:embed` 嵌入），支持从目录加载自定义 `SKILL.md` 及可选的 `tool.json`。
- **MCP 协议**：基于 `github.com/modelcontextprotocol/go-sdk`，支持 `stdio` 与 `http`/`sse` 传输，自动将外部工具接入代理工具注册表。
- **生命周期钩子（Hooks）**：支持 `session_start`、`session_end`、`turn_start`、`turn_end`、`pre_send`、`post_receive`、`pre_tool_use`、`post_tool_use`、`shutdown` 事件；动作支持 `command`、`prompt`、`http`、`agent`。
- **自定义指令与记忆**：自动加载用户级与项目级 `GOCLI.md`、`AGENTS.md`、`.gocli/INSTRUCTIONS.md`；支持记忆自动提取、检索与管理（`/memory`）。

### 3.5 斜杠命令
内置命令包括：`/help`（`h`、`?`）、`/mcp`、`/clear`、`/compact`（`c`）、`/status`（`s`）、`/memory`、`/plan`（`p`）、`/session`、`/permission`（`perm`）、`/resume`（`r`）、`/rewind`、`/skills`、`/review`。

## 4. 非目标（Out of Scope）

- 不提供 Web 官网、前端组件库或组件 Registry 服务。
- 不内置远程云端托管服务或账号体系；配置与会话默认保存在本地用户/项目目录。
- 不提供 Windows 原生的 tmux / iTerm2 多窗格团队集成，Windows 默认使用 `in-process` 模式。
