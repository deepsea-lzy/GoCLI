# 项目架构说明（ARCHITECTURE）

## 1. 总体架构

GoCLI 采用典型的 Go `cmd/` + `internal/` 分层架构。终端 UI（Bubble Tea）与核心代理循环解耦，通过 Go channel（`AgentEvent`）进行流式事件通信；工具、权限、MCP、技能、子代理与团队均围绕统一的 `tools.Registry` 与 `agent.Agent` 协作。

```mermaid
flowchart TD
    Main["cmd/gocli (main.go / teammate.go)"] --> Config["internal/config"]
    Main --> Hooks["internal/hooks"]
    Main --> TUI["internal/tui (Bubble Tea Model)"]

    TUI --> Commands["internal/commands"]
    TUI --> Agent["internal/agent (Agent Loop)"]
    TUI --> Session["internal/session"]
    TUI --> History["internal/history"]
    TUI --> Skills["internal/skills"]
    TUI --> MCP["internal/mcp"]
    TUI --> Memory["internal/memory"]
    TUI --> Worktree["internal/worktree"]

    Agent --> LLM["internal/llm"]
    Agent --> Conv["internal/conversation"]
    Agent --> Compact["internal/compact"]
    Agent --> ToolResult["internal/toolresult"]
    Agent --> Prompt["internal/prompt"]
    Agent --> Perm["internal/permissions"]
    Agent --> Tools["internal/tools (Registry)"]
    Agent --> FileHistory["internal/filehistory"]
    Agent --> PlanFile["internal/planfile"]

    Tools --> Agents["internal/agents (Subagents)"]
    Tools --> Teams["internal/teams (Leader/Teammate)"]
    Tools --> Todo["internal/todo"]
    Tools --> MCP
    Tools --> Skills
```

## 2. 目录结构

```text
GoCLI/
├── cmd/gocli/                  # 程序入口
│   ├── main.go                 # TUI 主入口：解析参数、加载配置、校验 hooks、启动 Bubble Tea
│   └── teammate.go             # 队友子进程入口（tmux/多进程团队模式）
├── internal/
│   ├── agent/                  # 核心代理循环、事件定义、流式工具执行器
│   ├── agents/                 # 子代理定义解析（AgentDefinition）、加载器、工具过滤与调度
│   ├── commands/               # 斜杠命令注册表、内置命令定义与补全
│   ├── compact/                # 上下文压缩与超限恢复策略
│   ├── config/                 # 多级 YAML 配置加载、合并与校验
│   ├── conversation/           # 对话消息状态管理
│   ├── filehistory/            # 文件修改历史（供 /rewind 回退使用）
│   ├── history/                # 终端输入历史记录
│   ├── hooks/                  # 生命周期钩子引擎（command / prompt / http / agent）
│   ├── llm/                    # 多协议 LLM 客户端（anthropic / openai / openai-compat）与模型解析
│   ├── mcp/                    # MCP 客户端（stdio / http / sse）及工具桥接
│   ├── memory/                 # 记忆读写、扫描、相关性检索、指令加载及 extractor 子包
│   ├── permissions/            # 权限模式矩阵、规则、路径沙箱、危险命令正则检测
│   ├── planfile/               # 计划模式文件管理
│   ├── prompt/                 # System Prompt 构建器与计划模式提示段落
│   ├── session/                # 会话持久化与恢复
│   ├── skills/                 # 技能目录解析、执行器、安装工具与 embed 内置技能
│   ├── teams/                  # 团队协作、协调器、FileMailBox、in-process（默认）/tmux/iTerm2 后端
│   ├── todo/                   # 会话级任务列表存储与 CRUD 工具
│   ├── toolresult/             # 工具结果预算、溢出记录与重建状态
│   ├── tools/                  # 工具接口、Registry、输出截断及内置文件/Shell/搜索/Worktree 工具
│   ├── tui/                    # 拆分后的 Bubble Tea 界面模块
│   │   ├── tui.go              # 主 Model 初始化与 Update 循环
│   │   ├── view.go             # 视图渲染布局
│   │   ├── render.go           # 消息与 Markdown 渲染
│   │   ├── stream.go           # LLM 流式事件与工具输出消费
│   │   ├── input.go            # 输入框、快捷键与补全
│   │   ├── agent.go            # 代理/MCP/工具初始化与绑定
│   │   ├── commands.go         # 斜杠命令执行与上下文组装
│   │   ├── skills.go           # 技能注册为命令与工具
│   │   ├── resume.go           # /resume 会话恢复交互
│   │   ├── rewind.go           # /rewind 检查点回退交互
│   │   ├── dialog_askuser.go   # AskUser 交互弹窗
│   │   ├── dialog_permission.go# 权限确认弹窗
│   │   ├── styles.go           # Lip Gloss 颜色与样式定义
│   │   ├── messages.go         # Bubble Tea 消息类型
│   │   ├── types.go            # TUI 内部数据结构
│   │   └── verbs.go            # 状态动词文案
│   └── worktree/               # Git worktree 创建、校验、环境变量、清理与会话恢复
├── config.example.yaml         # 配置文件模板
├── go.mod / go.sum             # Go 依赖声明
└── README.md                   # 项目简介与快速开始
```

## 3. 关键数据流与运行目录

### 3.1 配置加载优先级
`internal/config.LoadConfig("")` 按顺序加载并合并，后者覆盖前者：
1. `~/.gocli/config.yaml` — 用户全局配置
2. `./config.yaml` — 项目根目录配置
3. `.gocli/config.yaml` — 项目级隐藏配置
4. `.gocli/config.local.yaml` — 本地私有覆盖（不提交 Git）

合并规则：
- `providers`：若覆盖文件非空则整体替换。
- `permission_mode`：非空则覆盖。
- `mcp_servers`：按 `name` 合并/覆盖。
- `hooks`：追加合并。

### 3.2 本地持久化目录（`.gocli/` 与 `~/.gocli/`）
- `sessions/`：会话 JSONL 与快照（`.snapshot.json`），支撑 `/resume`。
- `file-history/`：按会话记录的文件历史快照，支撑 `/rewind`。
- `memory/`：用户级或项目级记忆文件。
- `plans/`：计划模式产出的计划文件。
- `skills/`：安装的自定义技能目录。
- `teams/`：团队协作的 `inboxes/` 文件邮箱目录（可通过环境变量 `GOCLI_TEAMS_DIR` 覆盖）。
- `prompt_history.jsonl`：终端输入历史。

### 3.3 工具执行与安全链
1. `agent.Agent` 接收 LLM 返回的工具调用。
2. 触发 `pre_tool_use` Hook（支持 `reject: true` 阻断）。
3. `permissions.Checker` 依据当前权限模式（`default` / `acceptEdits` / `plan` / `bypassPermissions`）、规则、`PathSandbox` 和 `DetectDangerous` 做出 `allow` / `deny` / `ask` 决策。
4. 如需用户确认，TUI 弹出 `dialog_permission` 等待选择。
5. 工具执行完成后，输出经过 `tools.TruncateOutput` 保护与 `toolresult` 预算管理。
6. 触发 `post_tool_use` Hook，并将结果写入对话上下文进入下一轮推理。

### 3.4 团队协作后端与跨平台
`internal/teams` 提供三种后端实现，当前 `TeamCreateTool` 通过 `detectBackend()` 固定选择 `in-process`：
- `in-process`（默认）：`StartInProcessMember` 创建 goroutine 运行 `RunInProcessTeammate`，与 Leader 共享 `TeamManager`、工具注册表与进程内 `AgentEvent` 事件流；TUI 通过进度通道展示工具活动。成员空闲时每 500ms 轮询 `FileMailBox`，由 `SendMessage` 唤醒，完成任务后向 `lead` 发送结果。适用于 Windows、Linux、macOS。
- `tmux`：`spawnTmuxTeammate` 通过 `tmux new-window` 启动 `gocli --teammate --team-name ... --agent-name ...` 子进程，任务先写入成员邮箱；父进程仅通过 `FileMailBox` 与子进程协作，不接收实时 `AgentEvent` 通道。仅适用于已运行 tmux 的类 Unix 环境；Windows 原生不支持（WSL/MSYS2 场景需自行确认 tmux 可用）。
- `iTerm2`：`spawnITermTeammate` 通过 macOS `osascript` 在 iTerm2 新建标签页运行队友子进程；仅限 macOS 且需 iTerm2 与自动化权限。
- 邮箱目录默认位于 `.gocli/teams/<team>/inboxes/`，可用环境变量 `GOCLI_TEAMS_DIR` 覆盖；文件锁采用锁文件 + 过期清理，适配本地与 CI 测试。

## 4. 核心依赖

| 依赖 | 用途 |
|------|------|
| `github.com/charmbracelet/bubbletea` | TUI 框架（Elm 架构） |
| `github.com/charmbracelet/bubbles` | 输入框、视口等终端组件 |
| `github.com/charmbracelet/lipgloss` | 终端样式与布局 |
| `github.com/charmbracelet/glamour` | Markdown 终端渲染 |
| `github.com/anthropics/anthropic-sdk-go` | Anthropic API SDK |
| `github.com/openai/openai-go` | OpenAI / 兼容 API SDK |
| `github.com/modelcontextprotocol/go-sdk` | MCP 协议客户端 SDK |
| `gopkg.in/yaml.v3` | YAML 配置与 Frontmatter 解析 |
