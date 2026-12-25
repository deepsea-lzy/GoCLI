# 构建与分发说明（DEPLOYMENT）

GoCLI 是单二进制命令行工具，无需 Web 服务器或数据库部署。本文档说明如何构建、安装、跨平台打包以及分发配置文件。

## 1. 本地构建与安装

### 直接构建
```bash
# Linux / macOS
go build -o gocli ./cmd/gocli/

# Windows (PowerShell)
go build -o gocli.exe ./cmd/gocli/
```

注入版本号构建并检查版本：
```bash
go build -ldflags "-X gocli/internal/version.Version=v0.2.0" -o gocli ./cmd/gocli/
./gocli --version
```

### 安装到 `$GOPATH/bin`
```bash
go install ./cmd/gocli/
```
确保 `$GOPATH/bin`（或 `go env GOPATH` 下的 `bin` 目录）已在系统 `PATH` 中，之后即可在任意项目目录下运行 `gocli`。

## 2. 跨平台交叉编译

```bash
# Linux amd64
GOOS=linux GOARCH=amd64 go build -o dist/gocli-linux-amd64 ./cmd/gocli/

# macOS arm64 (Apple Silicon)
GOOS=darwin GOARCH=arm64 go build -o dist/gocli-darwin-arm64 ./cmd/gocli/

# Windows amd64
GOOS=windows GOARCH=amd64 go build -o dist/gocli-windows-amd64.exe ./cmd/gocli/
```

Windows PowerShell 示例：
```powershell
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o dist/gocli-linux-amd64 ./cmd/gocli/
$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o dist/gocli-windows-amd64.exe ./cmd/gocli/
Remove-Item Env:GOOS, Env:GOARCH
```

## 3. 发布构建（GoReleaser）

仓库提供 `.goreleaser.yaml`，并通过 `.github/workflows/release.yml` 在推送 `v*` Tag 时自动构建 Linux / macOS / Windows（amd64 / arm64）发行包与校验文件。

本地预览构建产物：
```bash
goreleaser release --snapshot --clean
```

创建首个正式版本：
```bash
git tag v0.2.0
git push origin v0.2.0
```

## 4. 配置部署

运行 GoCLI 至少需要配置一个 LLM Provider：

1. 将仓库根目录的 `config.example.yaml` 复制到 `~/.gocli/config.yaml`（用户全局）或项目根目录 `./config.yaml`。
2. 填入 `name`、`protocol`（`anthropic` | `openai` | `openai-compat`）、`base_url`、`model`、`api_key`（也可留空并改用环境变量 `ANTHROPIC_API_KEY` / `OPENAI_API_KEY`）。
3. 常用可选配置：
   - `permission_mode`: `default` | `acceptEdits` | `plan` | `bypassPermissions`
   - `mcp_servers`: 配置 `stdio` 或 `http`/`sse` MCP 服务
   - `hooks`: 配置生命周期钩子

> **安全提醒**：不要将包含真实 `api_key` 的 `config.yaml` 或 `.gocli/config.local.yaml` 提交到 Git 仓库。

## 5. 运行环境依赖

- **必需**：支持 ANSI 颜色与 UTF-8 的终端（推荐 Windows Terminal、iTerm2、WezTerm、Alacritty 等）。
- **可选**：
  - `git`：使用 `/review`、Git worktree 隔离、文件变更对比时必需。
  - `tmux` / iTerm2：仅在显式使用多窗口队友子进程后端时需要。`tmux` 依赖类 Unix 环境的 tmux，iTerm2 仅 macOS；默认 `in-process` 团队模式无需这些依赖，Windows 请使用 `in-process`。
  - 外部 MCP Server 运行时（如 `node`/`npx`、`python`/`uvx` 等，取决于你配置的 `mcp_servers`）。

## 6. 发布前检查清单

- [ ] `go vet ./...` 无报错
- [ ] `go test ./...` 全部通过（确认无测试遗留目录写入仓库）
- [ ] `config.example.yaml` 与当前配置字段一致
- [ ] 更新 `CHANGELOG.md`
- [ ] 为发布提交创建 Git Tag（例如 `git tag v0.2.0`）
