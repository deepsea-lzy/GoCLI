# TODO — GoCLI 开发计划与当前进度

基于当前仓库代码状态与 Git 历史整理，用于跟踪近期整理项与后续演进方向。

## 当前进度

- [x] 项目由 Johnny Code 重构为 GoCLI，module 统一为 `gocli`，入口为 `cmd/gocli/`
- [x] 拆分 `internal/tui/tui.go` 为模块化文件（渲染、输入、流式、弹窗、命令、会话恢复/回退等）
- [x] 多模型支持（`anthropic`、`openai`、`openai-compat`）与上下文窗口自动解析
- [x] 权限系统（`default`、`acceptEdits`、`plan`、`bypassPermissions`）、路径沙箱与危险命令检测
- [x] 子代理系统、技能系统（含内置 `backend-interview`、`commit`、`test`）、MCP 客户端、记忆系统、Git worktree 隔离、团队协作基础能力
- [x] 项目基础文档体系搭建（`AGENTS.md`、`CHANGELOG.md`、`TODO.md`、`docs/`）

## 进行中 / 近期清理项

- [x] 审查并提交当前未提交的 TUI 改动（`internal/tui/render.go`、`resume.go`、`tui.go`、`view.go`），已完成并提交为 `fc3a956`
- [x] 清理仓库中遗留的测试输出目录：`internal/agent/-p/` 与 `internal/agent/notebook环境变量/`（后续仍需留意对应测试是否使用了 `t.TempDir()`）
- [x] 校正 `README.md` 与 `config.example.yaml` 中的 `permission_mode` 取值说明（`default | acceptEdits | plan | bypassPermissions`）
- [x] 从 `.gitignore` 移除 `docs/` 规则，将项目技术文档纳入版本管理
- [x] 确认 `README.md` 中仓库克隆地址是否需要从旧地址（`Johnny-Code.git`）更新，已更新为当前仓库地址

## 后续规划

- [x] 补充端到端/集成测试（`internal/agent/integration_test.go`），并建立 CI 工作流（`.github/workflows/ci.yml`，Ubuntu + Windows 执行 `go vet ./...` 与 `go test ./...`）
- [x] 打第一个 GoCLI 正式版本 Git Tag（`v0.2.0`）并完善发布构建（`.goreleaser.yaml` + `.github/workflows/release.yml`）
- [x] 完善 `internal/teams` 文档与跨平台说明（默认 `in-process`；`tmux`/iTerm2 为可选子进程后端，Windows 原生使用 `in-process`）
- [x] 补充核心子系统的单元测试覆盖（`internal/tui/tui_test.go` 权限模式/权限弹窗/历史与恢复筛选，`internal/agent/integration_test.go` 权限确认、拒绝、沙箱与 Hooks 拦截）
- [x] 补充 `internal/filehistory` 与 `internal/todo` 单元测试（备份/快照/回滚/上限/持久化，任务创建/查询/更新/删除/过滤/依赖去重与工具层执行）
- [x] 补充 `internal/conversation`、`internal/planfile`、`internal/prompt` 单元测试（消息管理/上下文注入/截断，计划文件生命周期与持久化，系统提示词构建/分段排序/环境检测/计划模式提醒）
- [x] 清理 `internal/tui/render.go` 中已弃用的 `strings.Title` 用法（改用 `cases.Title`）并补充 `internal/version` 与子代理标题渲染测试
- [x] 补充 `internal/config` 与 `internal/mcp` 离线单元测试（配置加载/分层合并/校验/密钥与 token 解析，MCP 配置辅助、请求头注入、内存协议客户端与工具包装器）
- [x] 补充 `internal/commands` 离线单元测试（注册表冲突检测/别名/补全/列表、命令解析，`help`/`mcp`/`status`/`memory`/`session`/`permission`/`skills`/`review` 处理器）
- [x] 补充 `internal/tools` 离线单元测试（`FileStateCache`、`EditFile`/`WriteFile` 读写与覆盖保护、`Grep` 过滤/正则错误/路径校验）
- [x] 补充 `internal/teams` 离线单元测试（`SendMessage`/`TeamCreate`/`TeamDelete` 工具、进度跟踪与活动描述、成员生命周期、消息注入与协调工具过滤）
- [x] 补充 `internal/agents` 离线单元测试（任务管理器状态/通知/取消与后台任务采纳、fork 会话构建、定义校验、活动进度发送与 slug 生成）
- [x] 优化 `internal/mcp/mcp.go` 中的版本号硬编码，引入 `internal/version` 包，支持通过 `-ldflags -X gocli/internal/version.Version=v0.2.0` 注入构建版本
- [x] 补充 `internal/llm` 离线单元测试（客户端协议分派与缺失密钥、错误类型与 Anthropic/OpenAI 错误分类、Anthropic/OpenAI/兼容协议消息构建、缓存控制标记与上下文长度错误识别）
- [x] 补充 `internal/skills` 离线单元测试（目录与 YAML 解析、正文加载与默认值、目录工具注册、`LoadSkill`/`InstallSkill`/`parse_resume` 工具、安装下载与错误路径、fork seed 与内联过滤）
