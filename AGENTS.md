# AGENTS.md — GoCLI 协作与开发规范

本文件面向人类开发者与 AI 编程助手（GoCLI 本身也会自动加载项目根目录的 `AGENTS.md`）。

## 项目概况

- **项目名称**：GoCLI（module: `gocli`）
- **语言与运行时**：Go `1.25.0+`
- **应用形态**：基于 Bubble Tea + Lip Gloss 的终端 AI 编程助手（CLI/TUI）
- **入口**：`cmd/gocli/main.go`（常规 TUI）、`cmd/gocli/teammate.go`（团队队友子进程模式）

## 架构约定

- 所有核心逻辑位于 `internal/` 下，按职责分包，禁止外部直接依赖内部实现。
- `cmd/gocli/` 只负责参数解析、配置加载、钩子校验和启动 Bubble Tea 程序。
- `internal/tui/` 负责终端界面、输入、流式渲染、弹窗和状态编排；业务逻辑尽量下沉到对应领域包（`agent`、`agents`、`tools`、`permissions`、`compact`、`memory`、`skills`、`teams`、`worktree`、`session`、`hooks`、`mcp`、`todo`、`toolresult` 等）。
- 新增工具（Tool）必须实现 `internal/tools.Tool` 接口并明确 `Category()`（`read` / `write` / `command`），以便权限系统正确拦截。
- 新增斜杠命令优先在 `internal/commands/commands.go` 的 `CreateDefaultRegistry()` 中注册，区分 `TypeLocal`、`TypeLocalUI`、`TypePrompt`、`TypeSkillFork`。
- 新增自定义 LLM 协议实现 `internal/llm.Client` 接口并在 `llm.NewClient` 中分发。

## 编码与安全规范

1. **错误与边界**：显式处理错误，避免吞掉关键错误；涉及工具输出时遵循 `tools.MaxOutputChars` / `tools.TruncateOutput` 截断保护。
2. **权限与沙箱**：不要绕过 `internal/permissions.Checker`、`DetectDangerous` 或 `PathSandbox`。修改文件读写、Shell 执行相关逻辑时需保留路径校验和危险命令检测。
3. **敏感信息**：绝不提交 `config.yaml`、真实 API Key、`.gocli/` 运行时数据或 `.claude/` 本地配置。配置模板改动同步更新 `config.example.yaml`。
4. **最小改动原则**：重构或修复 bug 时聚焦当前任务，避免顺带改动无关文件。
5. **测试产物清理**：测试中使用 `t.TempDir()`，不要向仓库目录写入临时文件或目录。

## 常用命令

```bash
# 运行
go run ./cmd/gocli/

# 构建二进制
go build -o gocli ./cmd/gocli/

# 运行全部测试
go test ./...

# 静态检查
go vet ./...
```

## 文档约定

- 根目录核心文档：`README.md`、`AGENTS.md`、`CHANGELOG.md`、`TODO.md`
- 技术文档位于 `docs/`：`PROJECT-SPEC.md`、`ARCHITECTURE.md`、`DEVELOPMENT.md`、`DEPLOYMENT.md`
- 更新模块结构、配置项、权限模式或斜杠命令时，同步更新对应文档。

## Git 与提交规范

- 使用简洁清晰的提交信息（支持中文或 Conventional Commits 风格，如 `docs: ...`、`fix: ...`、`feat: ...`、`refactor: ...`）。
- 提交前执行 `go test ./...`（若涉及网络/真实 API 的 live 测试可按需跳过）。
- 避免将本地未完成改动与文档或无关修改混入同一提交。
