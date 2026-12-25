package teams

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestDescribeActivity(t *testing.T) {
	cases := []struct {
		tool  string
		input map[string]interface{}
		want  string
	}{
		{"ReadFile", map[string]interface{}{"file_path": "a.go"}, "Reading a.go"},
		{"EditFile", map[string]interface{}{"file_path": "b.go"}, "Editing b.go"},
		{"WriteFile", map[string]interface{}{"file_path": "c.go"}, "Writing c.go"},
		{"Bash", map[string]interface{}{"command": "go test ./..."}, "Running go test ./..."},
		{"Bash", map[string]interface{}{"command": strings.Repeat("x", 50)}, "Running " + strings.Repeat("x", 40) + "…"},
		{"Glob", map[string]interface{}{"pattern": "**/*.go"}, "Searching **/*.go"},
		{"Grep", map[string]interface{}{"pattern": "TODO"}, "Grepping TODO"},
		{"Custom", nil, "Custom"},
	}
	for _, tc := range cases {
		if got := describeActivity(tc.tool, tc.input); got != tc.want {
			t.Errorf("describeActivity(%q, %v) = %q, want %q", tc.tool, tc.input, got, tc.want)
		}
	}
}

func TestTeammateProgressTracking(t *testing.T) {
	p := NewTeammateProgress("alice", "alpha", "Thinking")
	if p.Status != "running" || p.SpinnerVerb != "Thinking" || p.StartTime == 0 {
		t.Fatalf("initial progress = %+v", p)
	}
	if got := p.GetStatus(); got != "running" {
		t.Fatalf("GetStatus() = %q, want running", got)
	}
	if got := p.ActivitySummary(); got != "Thinking" {
		t.Fatalf("ActivitySummary() before tools = %q, want Thinking", got)
	}

	for i := 0; i < 7; i++ {
		p.RecordToolUse("ReadFile", map[string]interface{}{"file_path": fmt.Sprintf("f%d.go", i)})
	}
	if p.GetToolUseCount() != 7 {
		t.Fatalf("ToolUseCount = %d, want 7", p.GetToolUseCount())
	}
	if len(p.RecentActivities) != 5 {
		t.Fatalf("RecentActivities len = %d, want capped at 5", len(p.RecentActivities))
	}
	if p.RecentActivities[0].Description != "Reading f2.go" || p.RecentActivities[4].Description != "Reading f6.go" {
		t.Fatalf("RecentActivities = %+v", p.RecentActivities)
	}
	if p.LastActivity == nil || p.LastActivity.Description != "Reading f6.go" {
		t.Fatalf("LastActivity = %+v", p.LastActivity)
	}
	if got := p.ActivitySummary(); got != "Reading f6.go" {
		t.Fatalf("ActivitySummary() = %q, want Reading f6.go", got)
	}

	p.RecordTokens(100, 50)
	if got := p.GetTokenCount(); got != 150 {
		t.Fatalf("TokenCount = %d, want 150", got)
	}
	p.RecordTokens(10, 5)
	if got := p.GetTokenCount(); got != 15 {
		t.Fatalf("TokenCount after second record = %d, want 15", got)
	}

	p.SetStatus("idle")
	if got := p.GetStatus(); got != "idle" {
		t.Fatalf("GetStatus() = %q, want idle", got)
	}
}

func TestFormatTokens(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1.0k"},
		{1500, "1.5k"},
		{1_500_000, "1.5M"},
	}
	for _, tc := range cases {
		if got := FormatTokens(tc.in); got != tc.want {
			t.Errorf("FormatTokens(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRandomVerbFromList(t *testing.T) {
	for i := 0; i < 20; i++ {
		got := randomVerb()
		if got == "" || !slices.Contains(spinnerVerbs, got) {
			t.Fatalf("randomVerb() = %q, want one of spinnerVerbs", got)
		}
	}
}
