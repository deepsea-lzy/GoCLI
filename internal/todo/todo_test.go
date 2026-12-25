package todo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestStoreLoadSave(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir, "list-1")

	tasks, err := store.Load()
	if err != nil {
		t.Fatalf("load missing store: %v", err)
	}
	if tasks != nil {
		t.Fatalf("load missing store = %+v, want nil", tasks)
	}

	want := []*Task{{
		ID:          "t00000001",
		Subject:     "First",
		Description: "Do work",
		ActiveForm:  "Doing work",
		Status:      StatusPending,
		Blocks:      []string{"t00000002"},
		BlockedBy:   []string{},
		Metadata:    map[string]any{"source": "test"},
	}}
	if err := store.Save(want); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded tasks = %+v, want %+v", got, want)
	}

	path := filepath.Join(dir, ".gocli", "tasks", "list-1.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatalf("write invalid store: %v", err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("expected invalid JSON to fail")
	}
}

func TestTaskListCreateGetList(t *testing.T) {
	list := NewTaskList(NewStore(t.TempDir(), "tasks"))
	visible, err := list.Create("Visible", "Visible task", "Working", nil)
	if err != nil {
		t.Fatalf("create visible task: %v", err)
	}
	if !regexp.MustCompile(`^t[0-9a-f]{8}$`).MatchString(visible.ID) {
		t.Fatalf("generated ID = %q, want t + 8 hex chars", visible.ID)
	}
	if visible.Status != StatusPending {
		t.Fatalf("new task status = %q, want pending", visible.Status)
	}
	if visible.Blocks == nil || visible.BlockedBy == nil {
		t.Fatal("new task dependency slices should be initialized")
	}

	internal, err := list.Create("Hidden", "Internal task", "", map[string]any{"_internal": true})
	if err != nil {
		t.Fatalf("create internal task: %v", err)
	}

	tasks, err := list.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != visible.ID {
		t.Fatalf("listed tasks = %+v, want only visible task %s", tasks, visible.ID)
	}

	got, err := list.Get(internal.ID)
	if err != nil {
		t.Fatalf("get internal task: %v", err)
	}
	if got == nil || got.ID != internal.ID {
		t.Fatalf("get internal task = %+v, want task %s", got, internal.ID)
	}
	missing, err := list.Get("tmissing")
	if err != nil {
		t.Fatalf("get missing task: %v", err)
	}
	if missing != nil {
		t.Fatalf("get missing task = %+v, want nil", missing)
	}
}

func TestTaskListUpdate(t *testing.T) {
	list := NewTaskList(NewStore(t.TempDir(), "tasks"))
	target, err := list.Create("Old subject", "Old description", "Old form", map[string]any{
		"keep":   "old",
		"remove": "old",
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	blocked, err := list.Create("Blocked", "Blocked task", "", nil)
	if err != nil {
		t.Fatalf("create blocked task: %v", err)
	}
	blocker, err := list.Create("Blocker", "Blocker task", "", nil)
	if err != nil {
		t.Fatalf("create blocker: %v", err)
	}

	_, changed, err := list.Update(target.ID, map[string]any{
		"subject":      "New subject",
		"description":  "New description",
		"activeForm":   "New form",
		"status":       "in_progress",
		"owner":        "alice",
		"addBlocks":    []any{blocked.ID, blocked.ID, "t00000099"},
		"addBlockedBy": []any{blocker.ID, 42, blocker.ID},
		"metadata": map[string]any{
			"keep":   "updated",
			"remove": nil,
			"fresh":  "value",
		},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	wantChanged := []string{"subject", "description", "activeForm", "status", "owner", "blocks", "blockedBy", "metadata"}
	if !reflect.DeepEqual(changed, wantChanged) {
		t.Fatalf("changed = %v, want %v", changed, wantChanged)
	}

	got, err := list.Get(target.ID)
	if err != nil {
		t.Fatalf("reload updated task: %v", err)
	}
	if got == nil {
		t.Fatal("updated task not found")
	}
	if got.Subject != "New subject" || got.Description != "New description" || got.ActiveForm != "New form" {
		t.Fatalf("updated fields not persisted: %+v", got)
	}
	if got.Status != StatusInProgress || got.Owner != "alice" {
		t.Fatalf("updated status/owner = %q/%q", got.Status, got.Owner)
	}
	if !reflect.DeepEqual(got.Blocks, []string{blocked.ID, "t00000099"}) {
		t.Fatalf("blocks = %v", got.Blocks)
	}
	if !reflect.DeepEqual(got.BlockedBy, []string{blocker.ID}) {
		t.Fatalf("blockedBy = %v", got.BlockedBy)
	}
	if got.Metadata["keep"] != "updated" || got.Metadata["fresh"] != "value" {
		t.Fatalf("metadata = %v", got.Metadata)
	}
	if _, exists := got.Metadata["remove"]; exists {
		t.Fatalf("metadata still contains removed key: %v", got.Metadata)
	}

	_, changed, err = list.Update(target.ID, map[string]any{
		"subject": "New subject",
		"owner":   "alice",
	})
	if err != nil {
		t.Fatalf("no-op update: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("no-op changed = %v, want empty", changed)
	}

	missing, missingChanged, err := list.Update("tmissing", map[string]any{"subject": "x"})
	if err != nil {
		t.Fatalf("update missing task: %v", err)
	}
	if missing != nil || missingChanged != nil {
		t.Fatalf("update missing task = %+v, %v; want nil", missing, missingChanged)
	}
}

func TestTaskListUpdateDeletesTask(t *testing.T) {
	list := NewTaskList(NewStore(t.TempDir(), "tasks"))
	target, err := list.Create("Delete me", "Temporary task", "", nil)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	deleted, changed, err := list.Update(target.ID, map[string]any{"status": "deleted"})
	if err != nil {
		t.Fatalf("delete task: %v", err)
	}
	if deleted == nil || deleted.ID != target.ID {
		t.Fatalf("deleted task = %+v, want task %s", deleted, target.ID)
	}
	if !reflect.DeepEqual(changed, []string{"deleted"}) {
		t.Fatalf("delete changed = %v, want [deleted]", changed)
	}
	got, err := list.Get(target.ID)
	if err != nil {
		t.Fatalf("get deleted task: %v", err)
	}
	if got != nil {
		t.Fatalf("get deleted task = %+v, want nil", got)
	}
}

func TestTaskCreateAndGetTools(t *testing.T) {
	ctx := context.Background()
	list := NewTaskList(NewStore(t.TempDir(), "tools"))
	createTool := &TaskCreateTool{List: list}

	result := createTool.Execute(ctx, map[string]any{"subject": "Only subject"})
	if !result.IsError || !strings.Contains(result.Output, "subject and description are required") {
		t.Fatalf("invalid create result = %+v", result)
	}
	result = createTool.Execute(ctx, map[string]any{
		"subject":     "Write tests",
		"description": "Cover the todo tools",
		"activeForm":  "Writing tests",
		"metadata":    map[string]any{"area": "todo"},
	})
	if result.IsError {
		t.Fatalf("create result error = %q", result.Output)
	}
	tasks, err := list.List()
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks after create = %+v, err = %v", tasks, err)
	}
	id := tasks[0].ID
	if !strings.Contains(result.Output, "Task #"+id+" created successfully") {
		t.Fatalf("create output = %q", result.Output)
	}

	getTool := &TaskGetTool{List: list}
	result = getTool.Execute(ctx, map[string]any{})
	if !result.IsError || !strings.Contains(result.Output, "taskId is required") {
		t.Fatalf("missing taskId get result = %+v", result)
	}
	result = getTool.Execute(ctx, map[string]any{"taskId": "tmissing"})
	if result.IsError || !strings.Contains(result.Output, "Task #tmissing not found") {
		t.Fatalf("unknown get result = %+v", result)
	}
	result = getTool.Execute(ctx, map[string]any{"taskId": id})
	if result.IsError || !strings.Contains(result.Output, "Subject: Write tests") || !strings.Contains(result.Output, "Description: Cover the todo tools") {
		t.Fatalf("get result = %+v", result)
	}
}

func TestTaskListTool(t *testing.T) {
	ctx := context.Background()
	list := NewTaskList(NewStore(t.TempDir(), "tools"))
	tool := &TaskListTool{List: list}

	result := tool.Execute(ctx, map[string]any{})
	if result.IsError || !strings.Contains(result.Output, "No tasks found") {
		t.Fatalf("empty list result = %+v", result)
	}

	completed, err := list.Create("Finished", "Completed task", "", nil)
	if err != nil {
		t.Fatalf("create completed task: %v", err)
	}
	if _, _, err := list.Update(completed.ID, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("complete task: %v", err)
	}
	second, err := list.Create("Blocked", "Blocked task", "", nil)
	if err != nil {
		t.Fatalf("create blocked task: %v", err)
	}
	if _, _, err := list.Update(second.ID, map[string]any{
		"owner":        "alice",
		"addBlockedBy": []any{completed.ID, "tmissing"},
	}); err != nil {
		t.Fatalf("update blocked task: %v", err)
	}

	result = tool.Execute(ctx, map[string]any{})
	if result.IsError {
		t.Fatalf("list tool error = %q", result.Output)
	}
	lines := strings.Split(strings.TrimSpace(result.Output), "\n")
	if len(lines) != 2 {
		t.Fatalf("list output lines = %q", result.Output)
	}
	wantCompleted := fmt.Sprintf("#%s [completed] Finished", completed.ID)
	wantBlocked := fmt.Sprintf("#%s [pending] Blocked (owner: alice) [blocked by: tmissing]", second.ID)
	if lines[0] != wantCompleted {
		t.Fatalf("first line = %q, want %q", lines[0], wantCompleted)
	}
	if lines[1] != wantBlocked {
		t.Fatalf("second line = %q, want %q", lines[1], wantBlocked)
	}
}

func TestTaskUpdateTool(t *testing.T) {
	ctx := context.Background()
	list := NewTaskList(NewStore(t.TempDir(), "tools"))
	created, err := list.Create("Initial", "Initial description", "", nil)
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	tool := &TaskUpdateTool{List: list}

	result := tool.Execute(ctx, map[string]any{})
	if !result.IsError || !strings.Contains(result.Output, "taskId is required") {
		t.Fatalf("missing taskId result = %+v", result)
	}
	result = tool.Execute(ctx, map[string]any{"taskId": "tmissing", "subject": "x"})
	if !result.IsError || !strings.Contains(result.Output, "task #tmissing not found") {
		t.Fatalf("unknown task result = %+v", result)
	}
	result = tool.Execute(ctx, map[string]any{
		"taskId": idOrEmpty(created),
		"status": "in_progress",
		"owner":  "alice",
	})
	if result.IsError || !strings.Contains(result.Output, "updated") {
		t.Fatalf("update result = %+v", result)
	}
	got, err := list.Get(created.ID)
	if err != nil {
		t.Fatalf("get updated task: %v", err)
	}
	if got.Status != StatusInProgress || got.Owner != "alice" {
		t.Fatalf("updated task = %+v", got)
	}
	result = tool.Execute(ctx, map[string]any{"taskId": created.ID, "status": "in_progress"})
	if result.IsError || !strings.Contains(result.Output, "no changes applied") {
		t.Fatalf("no-op result = %+v", result)
	}
	result = tool.Execute(ctx, map[string]any{"taskId": created.ID, "status": "deleted"})
	if result.IsError || !strings.Contains(result.Output, "updated: deleted") {
		t.Fatalf("delete result = %+v", result)
	}
	got, err = list.Get(created.ID)
	if err != nil {
		t.Fatalf("get deleted task: %v", err)
	}
	if got != nil {
		t.Fatalf("deleted task still exists: %+v", got)
	}
}

func idOrEmpty(task *Task) string {
	if task == nil {
		return ""
	}
	return task.ID
}
