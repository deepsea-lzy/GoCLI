# 开发指南（DEVELOPMENT）

## 1. 环境准备

- Go `1.25.0+`
- Git
- （可选）`tmux` / iTerm2：仅在显式使用 `tmux` / iTerm2 子进程团队后端时需要（`tmux` 需类 Unix 环境，iTerm2 需 macOS）；默认 `in-process` 后端无需额外依赖，Windows 直接使用 `in-process`
- 至少一个可用的 LLM API Key（Anthropic / OpenAI / OpenAI 兼容接口）

## 2. 本地运行与调试

```bash
# 1. 准备本地配置（config.yaml 已被 .gitignore 忽略）
cp config.example.yaml config.yaml
# 编辑 config.yaml 填入 provider、base_url、model 与 api_key

# 2. 启动 TUI
go run ./cmd/gocli/

# 3. 也可以通过环境变量提供 API Key（当 config.yaml 未设置 api_key 时）
# anthropic: ANTHROPIC_API_KEY
# openai / openai-compat: OPENAI_API_KEY
```

## 3. 测试与静态检查

```bash
# 运行全部单元测试
go test ./...

# 运行指定包测试
go test ./internal/permissions/... ./internal/compact/...

# 静态检查
go vet ./...

# 检查构建是否通过
go build ./cmd/gocli/
```

> **提示**：
> - live 测试（`internal/agent/agent_live_test.go`、`internal/mcp/mcp_test.go`）默认跳过；需要真实 API 或外部 MCP Server 时设置 `GOCLI_LIVE_TESTS=1` 运行。
> - CI 工作流位于 `.github/workflows/ci.yml`，在 Ubuntu 与 Windows 上执行 `go vet ./...` 与 `go test ./...`。
> - 编写测试时务必使用 `t.TempDir()` 存放临时文件，避免污染工作区。

## 4. 常见扩展开发流程

### 4.1 新增内置工具（Tool）
1. 在 `internal/tools/` 下新建文件并实现 `tools.Tool` 接口：
   - `Name() string`
   - `Description() string`
   - `Category() tools.ToolCategory`（`CategoryRead` / `CategoryWrite` / `CategoryCommand`）
   - `Schema() map[string]any`
   - `Execute(ctx context.Context, args map[string]any) tools.ToolResult`
2. 如需延迟加载，可同时实现 `tools.DeferrableTool`；系统级工具可实现 `tools.SystemTool`。
3. 在 `internal/tui/tui.go` 或 `internal/tui/agent.go` 的 `registerAgentTools` 中调用 `m.registry.Register(...)`。
4. 补充对应 `*_test.go` 单元测试（覆盖正常路径、参数校验与输出截断）。

### 4.2 新增斜杠命令
1. 在 `internal/commands/commands.go` 的 `CreateDefaultRegistry()` 中注册 `*commands.Command`。
2. 选择合适的命令类型：
   - `TypeLocal`：纯数据/文本返回，直接通过 `Handler(ctx *Context)` 实现。
   - `TypeLocalUI`：需要直接操作 TUI 状态（如 `clear`、`compact`、`plan`、`resume`、`rewind`），并在 `internal/tui/commands.go` 中处理分支。
   - `TypePrompt`：将 `Handler` 返回值作为提示词发给 LLM（如 `/review`）。
   - `TypeSkillFork`：由技能系统注册，以独立上下文执行。
3. 确认 `Name` 和 `Aliases` 不与现有命令冲突（注册时冲突会 `panic`）。

### 4.3 新增内置技能（Skill）
1. 在 `internal/skills/builtins/<skill-name>/` 下添加 `SKILL.md`（可选添加 `tool.json`）。
2. `internal/skills/builtins.go` 使用 `//go:embed builtins/*` 自动嵌入，无需额外注册代码。
3. 若需用户级/项目级自定义技能，放置于 `~/.gocli/skills/<name>/SKILL.md` 或 `.gocli/skills/<name>/SKILL.md`。

### 4.4 配置与测试自定义子代理
- 在 `.gocli/agents/` 或用户目录放置含 YAML frontmatter 的 Markdown 文件。
- 支持字段见 `internal/agents/definition.go`（`name`、`description`、`tools`、`disallowedTools`、`model`、`maxTurns`、`permissionMode`、`skills`、`mcpServers`、`hooks`、`memory`、`background`、`isolation`、`initialPrompt`、`omitGocliMd`）。

### 4.5 配置与调试 Hooks
在 `config.yaml` 的 `hooks:` 字段中配置，启动时 `main.go` 会调用 `hooks.Validate` 进行校验；若配置非法会打印警告并忽略 hooks 启动。

支持事件：`session_start`、`session_end`、`turn_start`、`turn_end`、`pre_send`、`post_receive`、`pre_tool_use`、`post_tool_use`、`shutdown`。
支持动作：`command`、`prompt`、`http`、`agent`。

## 5. 代码修改建议

- 修改 TUI 时优先定位到对应职责文件（如渲染问题改 `render.go` / `view.go`，流式处理改 `stream.go`，弹窗改 `dialog_*.go`），避免把逻辑重新堆回 `tui.go`。
- 涉及权限模式、配置字段或命令清单的变更，同步更新 `config.example.yaml`、`README.md` 与 `docs/`。
