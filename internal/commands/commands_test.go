package commands

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestRegistryFindListComplete(t *testing.T) {
	r := NewRegistry()
	status := &Command{Name: "status", Aliases: []string{"s"}}
	clear := &Command{Name: "clear"}
	hidden := &Command{Name: "secret", Aliases: []string{"z"}, Hidden: true}
	r.Register(status)
	r.Register(clear)
	r.Register(hidden)

	if got := r.Find("status"); got != status {
		t.Fatalf("Find(status) = %p, want %p", got, status)
	}
	if got := r.Find("s"); got != status {
		t.Fatalf("Find(s) = %p, want %p", got, status)
	}
	if got := r.Find("missing"); got != nil {
		t.Fatalf("Find(missing) = %+v, want nil", got)
	}

	listed := r.ListCommands()
	if len(listed) != 2 || listed[0].Name != "clear" || listed[1].Name != "status" {
		t.Fatalf("ListCommands() = %+v, want [clear status]", listed)
	}
	completed := r.Complete("s")
	if !slices.Equal(completed, []string{"s", "status"}) {
		t.Fatalf("Complete(s) = %v, want [s status]", completed)
	}
	if got := r.Complete("z"); len(got) != 0 {
		t.Fatalf("Complete(z) = %v, want hidden alias omitted", got)
	}
}

func TestRegistryHasConflict(t *testing.T) {
	r := NewRegistry()
	r.Register(&Command{Name: "status", Aliases: []string{"s"}})

	cases := []struct {
		name string
		cmd  *Command
		want bool
	}{
		{"existing name", &Command{Name: "status"}, true},
		{"existing alias", &Command{Name: "other", Aliases: []string{"s"}}, true},
		{"alias collides with name", &Command{Name: "other", Aliases: []string{"status"}}, true},
		{"new command", &Command{Name: "other", Aliases: []string{"o"}}, false},
	}
	for _, tc := range cases {
		if got := r.HasConflict(tc.cmd); got != tc.want {
			t.Errorf("%s: HasConflict(%+v) = %v, want %v", tc.name, tc.cmd, got, tc.want)
		}
	}
}

func TestParse(t *testing.T) {
	cases := []struct {
		input string
		name  string
		args  string
	}{
		{"/help", "help", ""},
		{"/HELP status now", "help", "status now"},
		{"  /permission mode plan  ", "permission", "mode plan"},
		{"plain text", "", ""},
		{"/", "", ""},
	}
	for _, tc := range cases {
		name, args := Parse(tc.input)
		if name != tc.name || args != tc.args {
			t.Errorf("Parse(%q) = (%q, %q), want (%q, %q)", tc.input, name, args, tc.name, tc.args)
		}
	}
}

func TestDefaultRegistry(t *testing.T) {
	r := CreateDefaultRegistry()

	aliases := map[string]string{
		"h":    "help",
		"?":    "help",
		"c":    "compact",
		"s":    "status",
		"p":    "plan",
		"perm": "permission",
		"r":    "resume",
	}
	for alias, want := range aliases {
		cmd := r.Find(alias)
		if cmd == nil || cmd.Name != want {
			t.Errorf("Find(%q) = %+v, want %q", alias, cmd, want)
		}
	}

	if got := r.Find("clear"); got == nil || got.Type != TypeLocalUI {
		t.Fatalf("clear command = %+v, want local-ui", got)
	}
	if got := r.Find("review"); got == nil || got.Type != TypePrompt {
		t.Fatalf("review command = %+v, want prompt", got)
	}
}

func TestHelpHandler(t *testing.T) {
	r := CreateDefaultRegistry()
	help := r.Find("help")

	all := help.Handler(&Context{})
	for _, want := range []string{"可用命令：", "/status, /s", "输入 /help <命令> 查看详情。"} {
		if !strings.Contains(all, want) {
			t.Errorf("help output missing %q: %q", want, all)
		}
	}

	detail := help.Handler(&Context{Args: "s"})
	for _, want := range []string{"/status — 显示当前状态", "别名：s"} {
		if !strings.Contains(detail, want) {
			t.Errorf("status help missing %q: %q", want, detail)
		}
	}
	if got := help.Handler(&Context{Args: "missing"}); got != "未知命令：missing" {
		t.Errorf("unknown help = %q", got)
	}
}

func TestMCPHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("mcp")
	if got := cmd.Handler(&Context{}); got != "未配置 MCP 服务器" {
		t.Errorf("nil MCPInfo = %q", got)
	}
	if got := cmd.Handler(&Context{MCPInfo: func() string { return "" }}); got != "没有已连接的 MCP 服务器" {
		t.Errorf("empty MCPInfo = %q", got)
	}
	if got := cmd.Handler(&Context{MCPInfo: func() string { return "server: ready" }}); got != "server: ready" {
		t.Errorf("MCPInfo = %q", got)
	}
}

func TestStatusHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("status")
	ctx := &Context{
		PermissionMode: func() string { return "plan" },
		TokenCount:     func() (int, int) { return 120, 45 },
		ToolCount:      func() int { return 7 },
		MemoryList:     func() []string { return []string{"a", "b"} },
		Model:          "test-model",
		WorkDir:        "/tmp/project",
	}
	got := cmd.Handler(ctx)
	for _, want := range []string{
		"GoCLI 状态",
		"模式：     plan",
		"Token：    120 入 / 45 出",
		"工具：     7 已启用",
		"记忆：     2 条",
		"模型：     test-model",
		"目录：     /tmp/project",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("status output missing %q: %q", want, got)
		}
	}
}

func TestMemoryHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("memory")
	memories := []string(nil)
	cleared := false
	ctx := &Context{
		MemoryList:  func() []string { return memories },
		MemoryClear: func() { cleared = true },
	}

	if got := cmd.Handler(ctx); got != "暂无存储的记忆。" {
		t.Errorf("empty memory = %q", got)
	}

	long := strings.Repeat("x", 85)
	memories = []string{"short", long}
	got := cmd.Handler(&Context{Args: "list", MemoryList: ctx.MemoryList, MemoryClear: ctx.MemoryClear})
	if !strings.Contains(got, "记忆（2 条）") || !strings.Contains(got, "1. short") {
		t.Errorf("memory list = %q", got)
	}
	if !strings.Contains(got, "2. "+strings.Repeat("x", 80)+"…") {
		t.Errorf("memory list should truncate long entry: %q", got)
	}
	if strings.Contains(got, strings.Repeat("x", 81)) {
		t.Errorf("memory list did not truncate at 80 chars: %q", got)
	}

	if got := cmd.Handler(&Context{Args: "clear", MemoryList: ctx.MemoryList, MemoryClear: ctx.MemoryClear}); got != "所有自动记忆已清除。" {
		t.Errorf("memory clear = %q", got)
	}
	if !cleared {
		t.Error("MemoryClear was not called")
	}
	if got := cmd.Handler(&Context{Args: "unknown", MemoryList: ctx.MemoryList, MemoryClear: ctx.MemoryClear}); got != "用法：/memory [list|clear]" {
		t.Errorf("memory unknown = %q", got)
	}
}

func TestSessionHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("session")
	calls := 0
	info := func() string {
		calls++
		return "session info"
	}

	for _, args := range []string{"", "info", "list"} {
		if got := cmd.Handler(&Context{Args: args, SessionInfo: info}); got != "session info" {
			t.Errorf("session %q = %q", args, got)
		}
	}
	if calls != 3 {
		t.Fatalf("SessionInfo calls = %d, want 3", calls)
	}
	if got := cmd.Handler(&Context{Args: "unknown", SessionInfo: info}); got != "用法：/session [list|info]" {
		t.Errorf("session unknown = %q", got)
	}
}

func TestPermissionHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("permission")
	ctx := &Context{PermissionMode: func() string { return "default" }}

	if got := cmd.Handler(ctx); got != "当前权限模式：default" {
		t.Errorf("permission info = %q", got)
	}
	if got := cmd.Handler(&Context{Args: "mode", PermissionMode: ctx.PermissionMode}); got != "用法：/permission mode <default|acceptEdits|plan|bypassPermissions>" {
		t.Errorf("permission mode usage = %q", got)
	}
	if got := cmd.Handler(&Context{Args: "mode plan", PermissionMode: ctx.PermissionMode}); got != "此上下文中不支持切换权限模式。" {
		t.Errorf("permission mode unsupported = %q", got)
	}

	var selected string
	setMode := func(mode string) error {
		selected = mode
		return nil
	}
	if got := cmd.Handler(&Context{Args: "mode acceptEdits", PermissionMode: ctx.PermissionMode, SetPermissionMode: setMode}); got != "权限模式已设置为：acceptEdits" {
		t.Errorf("permission set mode = %q", got)
	}
	if selected != "acceptEdits" {
		t.Errorf("selected mode = %q, want acceptEdits", selected)
	}
	if got := cmd.Handler(&Context{Args: "mode bad", PermissionMode: ctx.PermissionMode, SetPermissionMode: func(string) error {
		return errors.New("invalid mode")
	}}); got != "invalid mode" {
		t.Errorf("permission set mode error = %q", got)
	}
	if got := cmd.Handler(&Context{Args: "rules", PermissionMode: ctx.PermissionMode}); got != "用法：/permission [info|mode <模式>|rules]" {
		t.Errorf("permission unknown = %q", got)
	}
}

func TestSkillsHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("skills")
	if got := cmd.Handler(&Context{SkillList: func() []SkillInfo { return nil }}); got != "没有已安装的技能。\n\n将技能添加到 .gocli/skills/<技能名>/SKILL.md" {
		t.Errorf("empty skills = %q", got)
	}

	longDesc := strings.Repeat("d", 105)
	got := cmd.Handler(&Context{SkillList: func() []SkillInfo {
		return []SkillInfo{{Name: "review", Description: longDesc}, {Name: "test", Description: "run tests"}}
	}})
	for _, want := range []string{"可用技能（2）：", "/review", strings.Repeat("d", 100) + "…", "/test", "run tests", "输入 /<技能名> 来调用技能。"} {
		if !strings.Contains(got, want) {
			t.Errorf("skills output missing %q: %q", want, got)
		}
	}
	if strings.Contains(got, strings.Repeat("d", 101)) {
		t.Errorf("skill description was not truncated: %q", got)
	}
}

func TestReviewHandler(t *testing.T) {
	cmd := CreateDefaultRegistry().Find("review")
	plain := cmd.Handler(&Context{})
	if !strings.Contains(plain, "Please review the current git diff") || strings.Contains(plain, "Additional focus:") {
		t.Fatalf("review prompt = %q", plain)
	}
	withArgs := cmd.Handler(&Context{Args: "security"})
	if !strings.Contains(withArgs, "Additional focus: security") {
		t.Fatalf("review prompt with args = %q", withArgs)
	}
}

func TestParseSubcommand(t *testing.T) {
	cases := []struct {
		input string
		sub   string
		rest  string
	}{
		{"", "", ""},
		{"LIST", "list", ""},
		{"  mode   plan  ", "mode", "plan"},
		{"mode a b", "mode", "a b"},
	}
	for _, tc := range cases {
		sub, rest := parseSubcommand(tc.input)
		if sub != tc.sub || rest != tc.rest {
			t.Errorf("parseSubcommand(%q) = (%q, %q), want (%q, %q)", tc.input, sub, rest, tc.sub, tc.rest)
		}
	}
}
