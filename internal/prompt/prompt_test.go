package prompt

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBuilderBuildOrdersAndTrimsSections(t *testing.T) {
	builder := NewBuilder().
		Add(Section{Name: "late", Priority: 20, Content: "  second  "}).
		Add(Section{Name: "empty", Priority: 15, Content: " \n\t "}).
		Add(Section{Name: "first", Priority: 10, Content: "\nfirst\n"})

	if got := builder.Build(); got != "first\n\nsecond" {
		t.Fatalf("Build() = %q, want %q", got, "first\n\nsecond")
	}
}

func TestBuildSystemPrompt(t *testing.T) {
	env := EnvironmentContext{
		WorkDir:   "/workspace",
		OS:        "linux",
		Arch:      "amd64",
		Shell:     "bash",
		IsGitRepo: true,
		GitBranch: "main",
		Model:     "gpt-test",
		Date:      "2026-12-25",
	}
	withSkill := BuildSystemPrompt(env, BuildOptions{SkillSection: "  Custom skill  "})
	for _, want := range []string{
		"你是 GoCLI",
		"# 环境",
		"工作目录: /workspace",
		"Git 分支: main",
		"模型: gpt-test",
		"日期: 2026-12-25",
		"Custom skill",
	} {
		if !strings.Contains(withSkill, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
	envIndex := strings.Index(withSkill, "# 环境")
	skillIndex := strings.Index(withSkill, "Custom skill")
	if envIndex == -1 || skillIndex == -1 || envIndex >= skillIndex {
		t.Fatalf("environment section index = %d, skill index = %d; want environment first", envIndex, skillIndex)
	}

	withoutSkill := BuildSystemPrompt(env, BuildOptions{})
	if strings.Contains(withoutSkill, "Custom skill") {
		t.Fatal("empty skill option should not add a skill section")
	}
}

func TestEnvironmentSection(t *testing.T) {
	linux := EnvironmentSection(EnvironmentContext{
		WorkDir: "/workspace",
		OS:      "linux",
		Arch:    "amd64",
		Shell:   "bash",
		Date:    "2026-12-25",
	})
	if linux.Name != "Environment" || linux.Priority != 70 {
		t.Fatalf("section metadata = %q/%d", linux.Name, linux.Priority)
	}
	for _, want := range []string{"工作目录: /workspace", "平台: linux/amd64", "Shell: bash", "是否 Git 仓库: false", "日期: 2026-12-25"} {
		if !strings.Contains(linux.Content, want) {
			t.Fatalf("linux environment missing %q: %q", want, linux.Content)
		}
	}
	if strings.Contains(linux.Content, "Windows 路径约定") || strings.Contains(linux.Content, "Git 分支:") || strings.Contains(linux.Content, "模型:") {
		t.Fatalf("linux environment contains optional fields: %q", linux.Content)
	}

	windows := EnvironmentSection(EnvironmentContext{
		WorkDir:   "C:\\workspace",
		OS:        "windows",
		Arch:      "arm64",
		Shell:     "powershell",
		IsGitRepo: true,
		GitBranch: "feature/prompt",
		Model:     "model-x",
		Date:      "2026-12-25",
	})
	for _, want := range []string{"Windows 路径约定", "是否 Git 仓库: true", "Git 分支: feature/prompt", "模型: model-x"} {
		if !strings.Contains(windows.Content, want) {
			t.Fatalf("windows environment missing %q: %q", want, windows.Content)
		}
	}
}

func TestDetectEnvironment(t *testing.T) {
	workDir := t.TempDir()
	env := DetectEnvironment(workDir)
	if env.WorkDir != workDir {
		t.Fatalf("WorkDir = %q, want %q", env.WorkDir, workDir)
	}
	if env.OS != runtime.GOOS || env.Arch != runtime.GOARCH {
		t.Fatalf("platform = %s/%s, want %s/%s", env.OS, env.Arch, runtime.GOOS, runtime.GOARCH)
	}
	if env.Shell == "" {
		t.Fatal("Shell should have a fallback")
	}
	if _, err := time.Parse("2006-01-02", env.Date); err != nil {
		t.Fatalf("Date = %q: %v", env.Date, err)
	}
}

func TestPlanModeReminders(t *testing.T) {
	full := BuildPlanModeReminder("/tmp/plan.md", false, 1)
	for _, want := range []string{
		"Plan mode is active.",
		"Plan file: /tmp/plan.md",
		"No plan file exists yet",
		"## Plan Workflow",
	} {
		if !strings.Contains(full, want) {
			t.Fatalf("full reminder missing %q", want)
		}
	}
	existing := BuildPlanModeReminder("/tmp/plan.md", true, 1)
	if !strings.Contains(existing, "A plan file already exists at /tmp/plan.md") {
		t.Fatalf("existing-plan reminder = %q", existing)
	}
	sparse := BuildPlanModeReminder("/tmp/plan.md", true, 6)
	if !strings.Contains(sparse, "Plan mode still active") || !strings.Contains(sparse, "/tmp/plan.md") || strings.Contains(sparse, "## Plan Workflow") {
		t.Fatalf("sparse reminder = %q", sparse)
	}

	exitWithoutPlan := BuildPlanModeExitReminder("/tmp/plan.md", false)
	if !strings.Contains(exitWithoutPlan, "## Exited Plan Mode") || strings.Contains(exitWithoutPlan, "/tmp/plan.md") {
		t.Fatalf("exit reminder without plan = %q", exitWithoutPlan)
	}
	exitWithPlan := BuildPlanModeExitReminder("/tmp/plan.md", true)
	if !strings.Contains(exitWithPlan, "The plan file is located at /tmp/plan.md if you need to reference it.") {
		t.Fatalf("exit reminder with plan = %q", exitWithPlan)
	}
}
