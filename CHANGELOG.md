# Changelog

本文件记录 GoCLI 项目的主要变更。历史条目基于 Git 提交记录整理。

## [Unreleased]

### Changed
- 完善 `internal/teams` 文档与跨平台说明：明确默认 `in-process` 后端行为，`tmux` / iTerm2 为可选子进程后端及 Windows 兼容限制。
- 将 `internal/tui/render.go` 的 `strings.Title` 替换为 `cases.Title`，消除 Go 弃用用法，并将 `golang.org/x/text` 调整为直接依赖。

### Added
- 补充核心子系统单元测试：`internal/tui/tui_test.go` 覆盖权限模式循环、权限弹窗交互、工具标题、@文件引用展开、历史导航与会话筛选；`internal/agent/integration_test.go` 增加用户拒绝权限时的工具错误与文件未写入断言。
- 新增 `internal/filehistory` 与 `internal/todo` 单元测试：覆盖编辑备份、快照生成与裁剪、回滚恢复/缺备份删除、持久化，以及任务创建、查询、更新、删除、内部任务过滤、依赖去重、元数据合并与工具层执行。
- 新增 `internal/conversation`、`internal/planfile`、`internal/prompt` 单元测试：覆盖对话消息追加/截断/长期记忆注入、计划文件创建保存读取与重置、系统提示词分段排序/环境检测/计划模式提醒。
- 新增 `internal/version` 与 TUI 子代理标题渲染测试，覆盖默认版本号非空与 Agent 类型标题化显示。
- 新增 `internal/config` 与 `internal/mcp` 离线单元测试：覆盖配置加载、分层合并、校验、API Key/token 解析，以及 MCP 传输配置、请求头注入、内存传输客户端调用与工具包装器行为。
- 新增 `internal/commands` 离线单元测试：覆盖注册表冲突检测、别名解析、补全与列表、命令解析，以及 `help`/`mcp`/`status`/`memory`/`session`/`permission`/`skills`/`review` 处理器。
- 新增 `internal/tools` 离线单元测试：覆盖 `FileStateCache` 读取/修改校验、`EditFile`/`WriteFile` 的路径校验、覆盖保护与目录创建，以及 `Grep` 的包含文件过滤、正则错误与路径校验。
- 新增 `internal/teams` 离线单元测试：覆盖 `SendMessage`/`TeamCreate`/`TeamDelete` 工具、进度跟踪与活动描述、成员生命周期与取消、消息注入、`BuildTeammateAddendum` 及协调工具过滤。
- 新增 `internal/agents` 离线单元测试：覆盖任务管理器创建/状态/通知/取消/后台任务采纳、fork 会话构建、Agent 定义校验、进度事件发送与 slug 生成。
- 新增 `internal/llm` 离线单元测试：覆盖客户端协议分派与缺失 API Key、错误类型与 Anthropic/OpenAI 错误分类、Anthropic/OpenAI/兼容协议消息构建、缓存控制标记及上下文长度错误识别。
- 新增 `internal/skills` 离线单元测试：覆盖目录与 YAML 解析、正文加载与默认值、目录工具注册、`LoadSkill`/`InstallSkill`/`parse_resume` 工具、安装下载与错误路径、fork seed 及内联过滤。

### Fixed
- 修复 `internal/tui/` 中 Esc 键判断与 Bubble Tea 键名不一致的问题（`escape` → `esc`），权限确认、会话恢复等弹窗按 Esc 可正常关闭。
- 修复 `internal/todo` 中 `TaskList.Update` 单次更新里重复传入 `addBlocks` / `addBlockedBy` ID 时未去重的问题。
- 修复 `internal/teams` 文件邮箱高并发写入偶发丢消息的问题：锁获取改为按超时重试，并把 Windows 下锁文件处于删除挂起状态时返回的 `Access is denied` 视为竞争而非致命错误，同时补充测试错误断言。

## [0.2.0] - 2026-12-25

### Changed
- `internal/tui/`：持续优化渲染、会话恢复、视图与主状态管理。

### Added
- 新增项目文档：`AGENTS.md`、`CHANGELOG.md`、`TODO.md`、`docs/PROJECT-SPEC.md`、`docs/ARCHITECTURE.md`、`docs/DEVELOPMENT.md`、`docs/DEPLOYMENT.md`。
- 新增 CI 工作流 `.github/workflows/ci.yml`（Ubuntu + Windows 执行 `go vet ./...` 与 `go test ./...`）与 Agent 集成测试（文件工具往返、权限沙箱、Hooks 拦截）。
- 新增 GoReleaser 发布配置 `.goreleaser.yaml` 与 Release 工作流 `.github/workflows/release.yml`，推送 `v*` Tag 自动构建多平台发行包。

### Refactor
- 将项目从 Johnny Code 重构为 GoCLI（提交 `4764deb`）：
  - Go module 调整为 `gocli`，入口迁移至 `cmd/gocli/`。
  - 配置与状态目录统一为 `~/.gocli/` 与 `.gocli/`。
  - 拆分庞大的 `internal/tui/tui.go` 为多个职责模块：`agent.go`、`commands.go`、`dialog_askuser.go`、`dialog_permission.go`、`input.go`、`messages.go`、`render.go`、`resume.go`、`rewind.go`、`skills.go`、`stream.go`、`styles.go`、`types.go`、`verbs.go`、`view.go`。

### Improved
- 引入 `internal/version` 包，版本号支持通过 `-ldflags -X gocli/internal/version.Version=...` 注入，TUI 启动横幅与 MCP 客户端统一读取注入值；新增 `--version` 参数。
- 跨平台测试修复：Hooks 命令在 Windows 使用 `cmd.exe`，路径、符号链接与团队后端测试按平台适配；live 测试默认通过 `GOCLI_LIVE_TESTS=1` 显式开启。
- 优化多 Agent 协作机制（提交 `6dbefb4`）。
- 修复上下文压缩和权限系统模块相关问题（提交 `e93db3f`）。
- 多轮优化 TUI 体验并修复已知问题（提交 `00f714f`、`aba8957`、`efcb51f`、`3c06c54`）。

## [0.1.0] - Initial Commit

### Added
- Johnny Code v0.1.0 初始版本（提交 `0e1d6ab`）。
- 核心能力：多模型（Anthropic / OpenAI / OpenAI 兼容）、工具执行、权限模式、子代理、技能系统、团队协作、MCP 客户端、记忆系统、Git worktree 隔离、上下文压缩、会话恢复与回退。
