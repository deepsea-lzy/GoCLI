package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gocli/internal/agent"
	"gocli/internal/permissions"
	"gocli/internal/session"

	tea "github.com/charmbracelet/bubbletea"
)

func TestNextPermissionModeCycles(t *testing.T) {
	cases := []struct {
		from permissions.PermissionMode
		want permissions.PermissionMode
	}{
		{permissions.ModeDefault, permissions.ModeAcceptEdits},
		{permissions.ModeAcceptEdits, permissions.ModePlan},
		{permissions.ModePlan, permissions.ModeBypass},
		{permissions.ModeBypass, permissions.ModeDefault},
		{"unknown", permissions.ModeDefault},
	}
	for _, tc := range cases {
		if got := nextPermissionMode(tc.from); got != tc.want {
			t.Errorf("nextPermissionMode(%q) = %q, want %q", tc.from, got, tc.want)
		}
	}
}

func TestPermissionModeInfo(t *testing.T) {
	for _, mode := range []permissions.PermissionMode{
		permissions.ModeDefault,
		permissions.ModeAcceptEdits,
		permissions.ModePlan,
		permissions.ModeBypass,
	} {
		name, desc := permissionModeInfo(mode)
		if name == "" || desc == "" {
			t.Errorf("permissionModeInfo(%q) = (%q, %q), want non-empty", mode, name, desc)
		}
	}
	name, desc := permissionModeInfo(permissions.PermissionMode("custom"))
	if name != "custom" || desc != "" {
		t.Errorf("unknown mode info = (%q, %q)", name, desc)
	}
}

func TestToolTitle(t *testing.T) {
	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"ReadFile", map[string]any{"file_path": "/a/b/main.go"}, "Read main.go"},
		{"ReadFile", nil, "Read"},
		{"WriteFile", map[string]any{"file_path": "x.txt", "content": "a\nb"}, "Write x.txt (2 lines)"},
		{"EditFile", map[string]any{"file_path": "x.txt"}, "Edit x.txt"},
		{"Bash", map[string]any{"command": "echo hi"}, "Bash: echo hi"},
		{"Glob", map[string]any{"pattern": "**/*.go"}, "Glob: **/*.go"},
		{"Grep", map[string]any{"pattern": "TODO"}, "Grep: TODO"},
		{"Custom", nil, "Custom"},
	}
	for _, tc := range cases {
		if got := toolTitle(tc.name, tc.args); got != tc.want {
			t.Errorf("toolTitle(%q, %v) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestIndentBlock(t *testing.T) {
	got := indentBlock("a\n\nb", "> ")
	want := "> a\n\n> b"
	if got != want {
		t.Errorf("indentBlock = %q, want %q", got, want)
	}
}

func TestPastTense(t *testing.T) {
	cases := map[string]string{
		"read":      "read",
		"Preparing": "Prepared",
		"Editing":   "Edited",
		"Cooking":   "Cooked",
	}
	var m Model
	for in, want := range cases {
		if got := m.pastTense(in); got != want {
			t.Errorf("pastTense(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExpandAtRefs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hello ref"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	got := expandAtRefs("see @note.txt and @missing-ref")
	if !strings.Contains(got, "[File: note.txt]") || !strings.Contains(got, "hello ref") {
		t.Errorf("existing ref not expanded: %q", got)
	}
	if !strings.Contains(got, "@missing-ref") {
		t.Errorf("missing ref should stay unchanged: %q", got)
	}
}

func TestFitToWindowKeepsLastLines(t *testing.T) {
	m := Model{width: 80, height: 3}
	got := m.fitToWindow("l1\nl2\nl3\nl4\nl5")
	if got != "l3\nl4\nl5" {
		t.Errorf("fitToWindow = %q, want last 3 lines", got)
	}
	if got := (Model{}).fitToWindow("x"); got != "" {
		t.Errorf("uninitialized window should return empty, got %q", got)
	}
}

func TestHistoryNavigation(t *testing.T) {
	m := New(nil, nil, nil)
	m.textarea.SetValue("draft")
	m.historyEntries = []string{"first", "second"}

	m.historyUp()
	if got := m.textarea.Value(); got != "second" {
		t.Fatalf("after first up = %q, want second", got)
	}
	m.historyUp()
	if got := m.textarea.Value(); got != "first" {
		t.Fatalf("after second up = %q, want first", got)
	}
	m.historyUp()
	if got := m.textarea.Value(); got != "first" {
		t.Fatalf("extra up should stay at oldest, got %q", got)
	}
	m.historyDown()
	if got := m.textarea.Value(); got != "second" {
		t.Fatalf("after first down = %q, want second", got)
	}
	m.historyDown()
	if got := m.textarea.Value(); got != "draft" {
		t.Fatalf("after down to draft = %q, want draft", got)
	}
	m.historyDown()
	if got := m.textarea.Value(); got != "draft" {
		t.Fatalf("down past draft should stay draft, got %q", got)
	}
}

func TestPermissionDialogEnterSendsAllow(t *testing.T) {
	m := New(nil, nil, nil)
	respCh := make(chan agent.PermissionResponse, 1)
	m.permDialog = true
	m.permRespCh = respCh
	m.permCursor = 0

	updated, _ := m.handlePermDialog(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(Model)
	if got.permDialog {
		t.Error("permDialog should close after enter")
	}
	if got.permCursor != 0 {
		t.Errorf("permCursor = %d, want 0", got.permCursor)
	}
	select {
	case resp := <-respCh:
		if resp != agent.PermAllow {
			t.Errorf("response = %v, want PermAllow", resp)
		}
	default:
		t.Fatal("expected permission response")
	}
}

func TestPermissionDialogDownUpEscapeDenies(t *testing.T) {
	m := New(nil, nil, nil)
	respCh := make(chan agent.PermissionResponse, 1)
	m.permDialog = true
	m.permRespCh = respCh

	updated, _ := m.handlePermDialog(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.permCursor != 1 {
		t.Fatalf("permCursor = %d, want 1", m.permCursor)
	}
	updated, _ = m.handlePermDialog(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	updated, _ = m.handlePermDialog(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.permCursor != len(permOptions)-1 {
		t.Fatalf("permCursor = %d, want %d", m.permCursor, len(permOptions)-1)
	}
	updated, _ = m.handlePermDialog(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.permCursor != 1 {
		t.Fatalf("permCursor after up = %d, want 1", m.permCursor)
	}

	updated, _ = m.handlePermDialog(tea.KeyMsg{Type: tea.KeyEsc})
	got := updated.(Model)
	if got.permDialog {
		t.Error("permDialog should close after escape")
	}
	select {
	case resp := <-respCh:
		if resp != agent.PermDeny {
			t.Errorf("escape response = %v, want PermDeny", resp)
		}
	default:
		t.Fatal("expected deny response")
	}
}

func TestResumeFilterSessions(t *testing.T) {
	m := Model{
		height: 20,
		resumeSessions: []session.SessionInfo{
			{ID: "s1", FirstMessage: "fix login bug"},
			{ID: "s2", FirstMessage: "refactor parser"},
		},
	}
	m.resumeSearch = "login"
	m.resumeFilterSessions()
	if len(m.resumeFiltered) != 1 || m.resumeFiltered[0].ID != "s1" {
		t.Fatalf("filtered = %+v, want only s1", m.resumeFiltered)
	}
	if m.resumeCursor != 0 || m.resumeScrollTop != 0 {
		t.Errorf("cursor=%d scrollTop=%d, want 0/0", m.resumeCursor, m.resumeScrollTop)
	}

	m = Model{height: 10}
	if got := m.resumeVisibleCount(); got != 1 {
		t.Errorf("resumeVisibleCount = %d, want 1", got)
	}
}

func TestRenderBannerContainsVersion(t *testing.T) {
	m := New(nil, nil, nil)
	banner := m.renderBanner()
	if !strings.Contains(banner, "GoCLI ") {
		t.Errorf("banner missing version label: %q", banner)
	}
}

func TestRenderSubAgentBlockTitleCasesAgentType(t *testing.T) {
	cases := []struct {
		agentType string
		want      string
	}{
		{"explore", "Explore"},
		{"general-purpose", "General-Purpose"},
		{"", "Agent"},
	}
	for _, tc := range cases {
		sab := &subAgentBlock{agentType: tc.agentType, desc: "check", done: true}
		got := renderSubAgentBlock(sab, false)
		if !strings.Contains(got, "● "+tc.want+"(check)") {
			t.Errorf("renderSubAgentBlock(%q) = %q, want label %q", tc.agentType, got, tc.want)
		}
	}
}
