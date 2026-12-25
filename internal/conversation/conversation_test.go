package conversation

import (
	"strings"
	"testing"
)

func TestManagerMessageHelpers(t *testing.T) {
	m := NewManager()
	m.AddUserMessage("hello")
	m.AddAssistantMessage("hi")
	m.AddToolUseMessage("reading", "call-1", "ReadFile", map[string]any{"path": "README.md"})
	m.AddAssistantMessageWithTools("multiple", []ToolUseBlock{{
		ToolUseID: "call-2",
		ToolName:  "Grep",
		Arguments: map[string]any{"pattern": "todo"},
	}})
	m.AddAssistantFull("full", []ThinkingBlock{{
		Thinking:  "think",
		Signature: "sig",
	}}, []ToolUseBlock{{
		ToolUseID: "call-3",
		ToolName:  "WriteFile",
	}})
	m.AddToolResultMessage("call-1", "content", true)
	m.AddToolResultsMessage([]ToolResultBlock{
		{ToolUseID: "call-2", Content: "ok"},
		{ToolUseID: "call-3", Content: "failed", IsError: true},
	})
	m.AddSystemReminder("remember this")

	if m.Len() != 8 {
		t.Fatalf("Len() = %d, want 8", m.Len())
	}
	messages := m.GetMessages()
	if messages[0].Role != "user" || messages[0].Content != "hello" {
		t.Fatalf("messages[0] = %+v", messages[0])
	}
	if messages[1].Role != "assistant" || messages[1].Content != "hi" {
		t.Fatalf("messages[1] = %+v", messages[1])
	}
	if messages[2].Role != "assistant" || messages[2].Content != "reading" {
		t.Fatalf("messages[2] = %+v", messages[2])
	}
	if len(messages[2].ToolUses) != 1 || messages[2].ToolUses[0].ToolUseID != "call-1" || messages[2].ToolUses[0].Arguments["path"] != "README.md" {
		t.Fatalf("messages[2].ToolUses = %+v", messages[2].ToolUses)
	}
	if messages[3].Content != "multiple" || len(messages[3].ToolUses) != 1 || messages[3].ToolUses[0].ToolName != "Grep" {
		t.Fatalf("messages[3] = %+v", messages[3])
	}
	if messages[4].Content != "full" || len(messages[4].ThinkingBlocks) != 1 || messages[4].ThinkingBlocks[0].Signature != "sig" {
		t.Fatalf("messages[4] = %+v", messages[4])
	}
	if messages[4].ToolUses[0].ToolName != "WriteFile" {
		t.Fatalf("messages[4].ToolUses = %+v", messages[4].ToolUses)
	}
	if messages[5].Role != "user" || len(messages[5].ToolResults) != 1 || !messages[5].ToolResults[0].IsError {
		t.Fatalf("messages[5] = %+v", messages[5])
	}
	if messages[5].ToolResults[0].ToolUseID != "call-1" || messages[5].ToolResults[0].Content != "content" {
		t.Fatalf("messages[5].ToolResults = %+v", messages[5].ToolResults)
	}
	if messages[6].Role != "user" || len(messages[6].ToolResults) != 2 || !messages[6].ToolResults[1].IsError {
		t.Fatalf("messages[6] = %+v", messages[6])
	}
	wantReminder := "<system-reminder>\nremember this\n</system-reminder>"
	if messages[7].Role != "user" || messages[7].Content != wantReminder {
		t.Fatalf("messages[7] = %+v, want reminder %q", messages[7], wantReminder)
	}

	messages[0].Content = "mutated"
	if m.GetMessages()[0].Content != "hello" {
		t.Fatal("GetMessages returned a slice backed by internal state")
	}
}

func TestManagerAppendAndTruncate(t *testing.T) {
	m := NewManager()
	m.AddUserMessage("one")
	m.AppendMessage(Message{Role: "assistant", Content: "two"})
	m.AppendMessages([]Message{
		{Role: "user", Content: "three"},
		{Role: "assistant", Content: "four"},
	})
	if m.Len() != 4 {
		t.Fatalf("Len() = %d, want 4", m.Len())
	}

	m.TruncateTo(10)
	if m.Len() != 4 {
		t.Fatalf("Len() after out-of-range truncate = %d, want 4", m.Len())
	}
	m.TruncateTo(2)
	if m.Len() != 2 || m.GetMessages()[1].Content != "two" {
		t.Fatalf("messages after truncate = %+v", m.GetMessages())
	}
	m.TruncateTo(-1)
	if m.Len() != 0 {
		t.Fatalf("Len() after negative truncate = %d, want 0", m.Len())
	}
}

func TestManagerInjectLongTermMemory(t *testing.T) {
	m := NewManager()
	m.InjectLongTermMemory("", "")
	if m.Len() != 0 {
		t.Fatalf("empty injection added %d messages", m.Len())
	}

	m.AddUserMessage("question")
	m.InjectLongTermMemory("follow rules", "remember fact")
	if m.Len() != 2 {
		t.Fatalf("Len() after injection = %d, want 2", m.Len())
	}
	messages := m.GetMessages()
	if messages[0].Role != "user" || messages[1].Content != "question" {
		t.Fatalf("messages after injection = %+v", messages)
	}
	for _, want := range []string{
		"<system-reminder>",
		"# gocliMd",
		"follow rules",
		"# autoMemory",
		"remember fact",
		"# currentDate",
		"</system-reminder>",
	} {
		if !strings.Contains(messages[0].Content, want) {
			t.Fatalf("injected content missing %q: %q", want, messages[0].Content)
		}
	}

	first := messages[0].Content
	m.AddUserMessage("later")
	m.InjectLongTermMemory("other rules", "other memories")
	if m.Len() != 3 {
		t.Fatalf("second injection changed Len() to %d, want 3", m.Len())
	}
	if m.GetMessages()[0].Content != first {
		t.Fatal("second injection prepended another context message")
	}
}

func TestManagerSetLTMInjected(t *testing.T) {
	m := NewManager()
	m.AddUserMessage("question")
	m.SetLTMInjected()
	m.InjectLongTermMemory("follow rules", "remember fact")
	if m.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", m.Len())
	}
}
