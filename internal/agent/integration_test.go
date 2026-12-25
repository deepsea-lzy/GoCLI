package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gocli/internal/conversation"
	"gocli/internal/hooks"
	"gocli/internal/llm"
	"gocli/internal/permissions"
	"gocli/internal/tools"
)

func collectEventsCountingPermissions(ch <-chan AgentEvent) ([]AgentEvent, int) {
	var events []AgentEvent
	permCount := 0
	for ev := range ch {
		if perm, ok := ev.(PermissionRequestEvent); ok {
			permCount++
			perm.ResponseCh <- PermAllow
			continue
		}
		events = append(events, ev)
	}
	return events, permCount
}

func conversationHasToolOutput(msgs []conversation.Message, substr string) bool {
	for _, msg := range msgs {
		for _, tr := range msg.ToolResults {
			if strings.Contains(tr.Content, substr) {
				return true
			}
		}
	}
	return false
}

func TestAgentIntegrationReadWriteRoundTrip(t *testing.T) {
	workDir := t.TempDir()
	target := filepath.Join(workDir, "notes.txt")

	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.ToolCallStart{ToolName: "WriteFile", ToolID: "w1"},
				llm.ToolCallComplete{ToolID: "w1", ToolName: "WriteFile", Arguments: map[string]any{
					"file_path": target,
					"content":   "integration ok\n",
				}},
				llm.StreamEnd{StopReason: "tool_use"},
			}
		},
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.ToolCallStart{ToolName: "ReadFile", ToolID: "r1"},
				llm.ToolCallComplete{ToolID: "r1", ToolName: "ReadFile", Arguments: map[string]any{
					"file_path": target,
				}},
				llm.StreamEnd{StopReason: "tool_use"},
			}
		},
		func(msgs []conversation.Message) []llm.StreamEvent {
			if !conversationHasToolOutput(msgs, "integration ok") {
				t.Error("ReadFile result missing from conversation sent to model")
			}
			return []llm.StreamEvent{
				llm.TextDelta{Text: "round trip complete"},
				llm.StreamEnd{StopReason: "end_turn"},
			}
		},
	}}

	dt := tools.CreateDefaultTools()
	ag := New(client, dt.Registry, "anthropic")
	ag.WorkDir = workDir
	ag.Checker = permissions.NewChecker(
		permissions.NewPathSandbox(workDir),
		&permissions.RuleEngine{},
		permissions.ModeDefault,
	)

	conv := conversation.NewManager()
	conv.AddUserMessage("write notes then read them back")
	events, permCount := collectEventsCountingPermissions(ag.Run(context.Background(), conv))

	if permCount == 0 {
		t.Error("expected permission prompt for WriteFile in default mode")
	}
	if got := getStreamText(events); got != "round trip complete" {
		t.Errorf("final text = %q, want %q", got, "round trip complete")
	}
	results := getToolResults(events)
	if len(results) != 2 {
		t.Fatalf("expected 2 tool results, got %d", len(results))
	}
	for _, r := range results {
		if r.IsError {
			t.Fatalf("tool %s failed: %s", r.ToolName, r.Output)
		}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target file: %v", err)
	}
	if string(data) != "integration ok\n" {
		t.Errorf("file content = %q, want %q", string(data), "integration ok\n")
	}
}

func TestAgentIntegrationSandboxBlocksOutsideWrite(t *testing.T) {
	workDir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home directory available")
	}
	outside := filepath.Join(home, "gocli-integration-sandbox-escape.txt")
	if _, err := os.Stat(outside); err == nil {
		t.Skip("test path already exists")
	}

	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.ToolCallStart{ToolName: "WriteFile", ToolID: "w1"},
				llm.ToolCallComplete{ToolID: "w1", ToolName: "WriteFile", Arguments: map[string]any{
					"file_path": outside,
					"content":   "escaped",
				}},
				llm.StreamEnd{StopReason: "tool_use"},
			}
		},
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.TextDelta{Text: "done"},
				llm.StreamEnd{StopReason: "end_turn"},
			}
		},
	}}

	dt := tools.CreateDefaultTools()
	ag := New(client, dt.Registry, "anthropic")
	ag.WorkDir = workDir
	ag.Checker = permissions.NewChecker(
		permissions.NewPathSandbox(workDir),
		&permissions.RuleEngine{},
		permissions.ModeBypass,
	)

	conv := conversation.NewManager()
	conv.AddUserMessage("write outside the sandbox")
	events := collectEvents(ag.Run(context.Background(), conv))
	results := getToolResults(events)
	if len(results) != 1 || !results[0].IsError || !strings.Contains(results[0].Output, "Path sandbox") {
		t.Fatalf("expected sandbox denial, got %+v", results)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatalf("outside file should not be created, stat err = %v", err)
	}
}

func TestAgentIntegrationPreToolHookBlocksWrite(t *testing.T) {
	workDir := t.TempDir()
	target := filepath.Join(workDir, "blocked.txt")

	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.ToolCallStart{ToolName: "WriteFile", ToolID: "w1"},
				llm.ToolCallComplete{ToolID: "w1", ToolName: "WriteFile", Arguments: map[string]any{
					"file_path": target,
					"content":   "should not exist",
				}},
				llm.StreamEnd{StopReason: "tool_use"},
			}
		},
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.TextDelta{Text: "blocked"},
				llm.StreamEnd{StopReason: "end_turn"},
			}
		},
	}}

	dt := tools.CreateDefaultTools()
	ag := New(client, dt.Registry, "anthropic")
	ag.WorkDir = workDir
	ag.Checker = permissions.NewChecker(
		permissions.NewPathSandbox(workDir),
		&permissions.RuleEngine{},
		permissions.ModeBypass,
	)
	hookEngine := hooks.NewEngine()
	hookEngine.LoadHooks([]hooks.Hook{{
		ID:     "block-write",
		Event:  hooks.EventPreToolUse,
		Action: hooks.Action{Type: hooks.ActionPrompt, Message: "write is blocked by test hook"},
		Reject: true,
	}})
	ag.Hooks = hookEngine

	conv := conversation.NewManager()
	conv.AddUserMessage("write file")
	events := collectEvents(ag.Run(context.Background(), conv))
	results := getToolResults(events)
	if len(results) != 1 || !results[0].IsError || !strings.Contains(results[0].Output, "Blocked by hook") {
		t.Fatalf("expected hook block, got %+v", results)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target file should not be created, stat err = %v", err)
	}
}

func TestAgentIntegrationPermissionDenyReturnsToolError(t *testing.T) {
	workDir := t.TempDir()
	target := filepath.Join(workDir, "denied.txt")

	client := &dynamicMock{handlers: []func([]conversation.Message) []llm.StreamEvent{
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.ToolCallStart{ToolName: "WriteFile", ToolID: "w1"},
				llm.ToolCallComplete{ToolID: "w1", ToolName: "WriteFile", Arguments: map[string]any{
					"file_path": target,
					"content":   "should be denied",
				}},
				llm.StreamEnd{StopReason: "tool_use"},
			}
		},
		func([]conversation.Message) []llm.StreamEvent {
			return []llm.StreamEvent{
				llm.TextDelta{Text: "denied by user"},
				llm.StreamEnd{StopReason: "end_turn"},
			}
		},
	}}

	dt := tools.CreateDefaultTools()
	ag := New(client, dt.Registry, "anthropic")
	ag.WorkDir = workDir
	ag.Checker = permissions.NewChecker(
		permissions.NewPathSandbox(workDir),
		&permissions.RuleEngine{},
		permissions.ModeDefault,
	)

	conv := conversation.NewManager()
	conv.AddUserMessage("write file")
	var events []AgentEvent
	for ev := range ag.Run(context.Background(), conv) {
		if perm, ok := ev.(PermissionRequestEvent); ok {
			perm.ResponseCh <- PermDeny
			continue
		}
		events = append(events, ev)
	}
	results := getToolResults(events)
	if len(results) != 1 || !results[0].IsError || !strings.Contains(results[0].Output, "Permission denied by user") {
		t.Fatalf("expected user denial tool error, got %+v", results)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target file should not be created, stat err = %v", err)
	}
}
