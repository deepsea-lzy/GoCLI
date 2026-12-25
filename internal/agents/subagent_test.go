package agents

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"gocli/internal/agent"
	"gocli/internal/conversation"
)

func TestTaskManagerCreateAndLookup(t *testing.T) {
	tm := NewTaskManager()
	first := tm.CreateTask("alpha")
	second := tm.CreateTask("beta: detail")
	if first != "task_1" || second != "task_2" {
		t.Fatalf("task IDs = %q, %q; want task_1, task_2", first, second)
	}
	if len(tm.ListTasks()) != 2 {
		t.Fatalf("ListTasks len = %d, want 2", len(tm.ListTasks()))
	}
	if got := tm.GetTask("missing"); got != nil {
		t.Fatalf("GetTask(missing) = %+v, want nil", got)
	}
	if got := tm.FindByName("alpha"); got == nil || got.ID != first {
		t.Fatalf("FindByName(alpha) = %+v, want %s", got, first)
	}
	if got := tm.FindByName("beta"); got == nil || got.ID != second {
		t.Fatalf("FindByName(beta) = %+v, want %s", got, second)
	}
	if got := tm.FindByName("missing"); got != nil {
		t.Fatalf("FindByName(missing) = %+v, want nil", got)
	}
}

func TestTaskManagerStatusAndNotifications(t *testing.T) {
	tm := NewTaskManager()
	completedID := tm.CreateTask("complete me")
	failedID := tm.CreateTask("fail me")

	completed := tm.GetTask(completedID)
	if completed.Status != TaskPending || completed.CreatedAt.IsZero() {
		t.Fatalf("new task = %+v", completed)
	}
	tm.SetRunning(completedID, nil)
	if completed.Status != TaskRunning {
		t.Fatalf("running status = %q, want running", completed.Status)
	}
	tm.SetCompleted(completedID, "result text")
	if completed.Status != TaskCompleted || completed.Output != "result text" || completed.DoneAt.IsZero() {
		t.Fatalf("completed task = %+v", completed)
	}

	tm.SetFailed(failedID, "boom")
	failed := tm.GetTask(failedID)
	if failed.Status != TaskFailed || failed.Error != "boom" || failed.DoneAt.IsZero() {
		t.Fatalf("failed task = %+v", failed)
	}

	notes := tm.DrainNotifications()
	if len(notes) != 2 {
		t.Fatalf("notifications = %+v, want 2", notes)
	}
	if notes[0].TaskID != completedID || notes[0].Status != TaskCompleted || notes[0].Output != "result text" {
		t.Fatalf("completed notification = %+v", notes[0])
	}
	if notes[1].TaskID != failedID || notes[1].Status != TaskFailed || notes[1].Output != "boom" {
		t.Fatalf("failed notification = %+v", notes[1])
	}
	if again := tm.DrainNotifications(); len(again) != 0 {
		t.Fatalf("second DrainNotifications = %+v, want empty", again)
	}
}

func TestTaskManagerCancelTask(t *testing.T) {
	tm := NewTaskManager()
	id := tm.CreateTask("cancel me")
	canceled := false
	tm.SetRunning(id, func() { canceled = true })
	if !tm.CancelTask(id) {
		t.Fatal("CancelTask returned false for running task")
	}
	if !canceled {
		t.Fatal("CancelTask did not invoke cancel function")
	}
	task := tm.GetTask(id)
	if task.Status != TaskCancelled || task.DoneAt.IsZero() {
		t.Fatalf("cancelled task = %+v", task)
	}
	if tm.CancelTask("missing") {
		t.Fatal("CancelTask returned true for missing task")
	}
	if tm.CancelTask(tm.CreateTask("no cancel func")) {
		t.Fatal("CancelTask returned true without cancel function")
	}
}

func waitForTaskStatus(t *testing.T, tm *TaskManager, id string, want TaskStatus) *Task {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		if task := tm.GetTask(id); task != nil && task.Status == want {
			return task
		}
		select {
		case <-deadline:
			t.Fatalf("task %s did not reach status %q; current = %+v", id, want, tm.GetTask(id))
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestTaskManagerAdoptRunningSuccess(t *testing.T) {
	tm := NewTaskManager()
	ch := make(chan agent.AgentEvent, 3)
	id := tm.AdoptRunning("adopted task", ch, nil)
	ch <- agent.StreamText{Text: "hel"}
	ch <- agent.StreamText{Text: "lo"}
	close(ch)

	task := waitForTaskStatus(t, tm, id, TaskCompleted)
	if task.Name != "adopted: adopted task" || task.Output != "hello" {
		t.Fatalf("adopted task = %+v", task)
	}
}

func TestTaskManagerAdoptRunningError(t *testing.T) {
	tm := NewTaskManager()
	ch := make(chan agent.AgentEvent, 1)
	id := tm.AdoptRunning("failing task", ch, nil)
	ch <- agent.ErrorEvent{Message: "boom"}
	close(ch)

	task := waitForTaskStatus(t, tm, id, TaskFailed)
	if task.Error != "boom" {
		t.Fatalf("failed adopted task = %+v", task)
	}
}

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"abcdef", 3, "abc…"},
		{"abc", 3, "abc"},
		{"abc", 10, "abc"},
		{"", 0, ""},
	}
	for _, tc := range cases {
		if got := truncate(tc.in, tc.n); got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestSlugHelpers(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Hello, World!", "Hello-World"},
		{"a/b c", "a-b-c"},
		{"...", "subagent"},
		{strings.Repeat("a", 50), strings.Repeat("a", 40)},
	}
	for _, tc := range cases {
		if got := sanitizeSlugSegment(tc.in); got != tc.want {
			t.Errorf("sanitizeSlugSegment(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	slug := generateAgentSlug("anything")
	if !regexp.MustCompile(`^agent-a[0-9a-f]{7}$`).MatchString(slug) {
		t.Fatalf("generateAgentSlug() = %q, want agent-a + 7 hex chars", slug)
	}
}

func TestEmitProgress(t *testing.T) {
	emitProgress(nil, context.Background(), SubAgentProgress{AgentDesc: "ignored"})

	ch := make(chan SubAgentProgress, 1)
	want := SubAgentProgress{AgentDesc: "reading", AgentType: "explore"}
	emitProgress(ch, context.Background(), want)
	select {
	case got := <-ch:
		if got.AgentDesc != want.AgentDesc || got.AgentType != want.AgentType {
			t.Fatalf("progress = %+v, want %+v", got, want)
		}
	default:
		t.Fatal("progress was not delivered to buffered channel")
	}

	unbuffered := make(chan SubAgentProgress)
	done := make(chan struct{})
	go func() {
		emitProgress(unbuffered, context.Background(), want)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("emitProgress blocked on full channel")
	}
}

func TestBuildForkedConversationAddsInterruptedResultsAndTask(t *testing.T) {
	parent := conversation.NewManager()
	parent.AddUserMessage("question")
	parent.AddAssistantFull("calling", []conversation.ThinkingBlock{{Thinking: "plan", Signature: "sig"}}, []conversation.ToolUseBlock{
		{ToolUseID: "call-1", ToolName: "ReadFile", Arguments: map[string]any{"file_path": "a.go"}},
	})
	parent.AddToolResultsMessage([]conversation.ToolResultBlock{{
		ToolUseID: "call-1",
		Content:   "actual result",
	}})
	parent.AddAssistantMessage("answer")
	parent.AddAssistantFull("thinking answer", []conversation.ThinkingBlock{{Thinking: "more"}}, nil)
	parent.AddUserMessage("follow-up")

	forked := buildForkedConversation(parent, "do the task")
	msgs := forked.GetMessages()
	if len(msgs) != 8 {
		t.Fatalf("forked conversation len = %d, want 8: %+v", len(msgs), msgs)
	}
	if msgs[1].Content != "calling" || len(msgs[1].ToolUses) != 1 || len(msgs[1].ThinkingBlocks) != 1 {
		t.Fatalf("forked tool-use message = %+v", msgs[1])
	}
	if len(msgs[2].ToolResults) != 1 || msgs[2].ToolResults[0].ToolUseID != "call-1" || !strings.Contains(msgs[2].ToolResults[0].Content, "interrupted by fork") {
		t.Fatalf("interrupted tool result = %+v", msgs[2])
	}
	if len(msgs[3].ToolResults) != 1 || msgs[3].ToolResults[0].Content != "actual result" {
		t.Fatalf("preserved tool result = %+v", msgs[3])
	}
	if msgs[4].Role != "assistant" || msgs[4].Content != "answer" {
		t.Fatalf("assistant message = %+v", msgs[4])
	}
	if len(msgs[5].ThinkingBlocks) != 1 || msgs[5].Content != "thinking answer" {
		t.Fatalf("thinking assistant message = %+v", msgs[5])
	}
	if msgs[6].Role != "user" || msgs[6].Content != "follow-up" {
		t.Fatalf("follow-up message = %+v", msgs[6])
	}
	if msgs[7].Role != "user" || !strings.Contains(msgs[7].Content, ForkBoilerplateTag) || !strings.Contains(msgs[7].Content, "Your task:\ndo the task") {
		t.Fatalf("fork task message = %+v", msgs[7])
	}
}
