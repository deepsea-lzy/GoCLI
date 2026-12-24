# Changelog

本文件记录 GoCLI 项目的主要变更。历史条目基于 Git 提交记录整理。

## [Unreleased]

### Changed
- `internal/tui/`：持续优化渲染、会话恢复、视图与主状态管理（当前工作区存在未提交改动：`render.go`、`resume.go`、`tui.go`、`view.go`）。

### Added
- 新增项目文档：`AGENTS.md`、`CHANGELOG.md`、`TODO.md`、`docs/PROJECT-SPEC.md`、`docs/ARCHITECTURE.md`、`docs/DEVELOPMENT.md`、`docs/DEPLOYMENT.md`。

### Refactor
- 将项目从 Johnny Code 重构为 GoCLI（提交 `4764deb`）：
  - Go module 调整为 `gocli`，入口迁移至 `cmd/gocli/`。
  - 配置与状态目录统一为 `~/.gocli/` 与 `.gocli/`。
  - 拆分庞大的 `internal/tui/tui.go` 为多个职责模块：`agent.go`、`commands.go`、`dialog_askuser.go`、`dialog_permission.go`、`input.go`、`messages.go`、`render.go`、`resume.go`、`rewind.go`、`skills.go`、`stream.go`、`styles.go`、`types.go`、`verbs.go`、`view.go`。

### Improved
- 优化多 Agent 协作机制（提交 `6dbefb4`）。
- 修复上下文压缩和权限系统模块相关问题（提交 `e93db3f`）。
- 多轮优化 TUI 体验并修复已知问题（提交 `00f714f`、`aba8957`、`efcb51f`、`3c06c54`）。

## [0.1.0] - Initial Commit

### Added
- Johnny Code v0.1.0 初始版本（提交 `0e1d6ab`）。
- 核心能力：多模型（Anthropic / OpenAI / OpenAI 兼容）、工具执行、权限模式、子代理、技能系统、团队协作、MCP 客户端、记忆系统、Git worktree 隔离、上下文压缩、会话恢复与回退。
