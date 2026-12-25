package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeToolsTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileStateCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.txt")
	writeToolsTestFile(t, path, "one")
	cache := NewFileStateCache()

	if ok, msg := cache.Check(path); ok || !strings.Contains(msg, "has not been read yet") {
		t.Fatalf("unread Check = (%v, %q), want not-read error", ok, msg)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache.Record(path, "one", info.ModTime().UnixMilli())
	if ok, msg := cache.Check(path); !ok {
		t.Fatalf("recorded Check = (%v, %q), want ok", ok, msg)
	}

	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	if ok, msg := cache.Check(path); ok || !strings.Contains(msg, "has been modified since last read") {
		t.Fatalf("modified Check = (%v, %q), want modified error", ok, msg)
	}

	cache.Update(path, "two")
	if ok, msg := cache.Check(path); !ok {
		t.Fatalf("updated Check = (%v, %q), want ok", ok, msg)
	}
}

func TestEditFileToolReplacesUniqueString(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "note.txt")
	writeToolsTestFile(t, path, "hello world")
	cache := NewFileStateCache()
	tool := &EditFileTool{FileStateCache: cache}

	res := tool.Execute(ctx, map[string]any{
		"file_path":  path,
		"old_string": "world",
		"new_string": "gocli",
	})
	if !res.IsError || !strings.Contains(res.Output, "has not been read yet") {
		t.Fatalf("unread edit result = %+v", res)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache.Record(path, "hello world", info.ModTime().UnixMilli())
	res = tool.Execute(ctx, map[string]any{
		"file_path":  path,
		"old_string": "world",
		"new_string": "gocli",
	})
	if res.IsError || !strings.Contains(res.Output, "Successfully edited") {
		t.Fatalf("edit result = %+v", res)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello gocli" {
		t.Fatalf("edited content = %q, want %q", string(data), "hello gocli")
	}
	if ok, msg := cache.Check(path); !ok {
		t.Fatalf("cache after edit = (%v, %q), want ok", ok, msg)
	}
}

func TestEditFileToolErrors(t *testing.T) {
	ctx := context.Background()
	tool := &EditFileTool{}

	res := tool.Execute(ctx, map[string]any{})
	if !res.IsError || res.Output != "Error: file_path is required" {
		t.Fatalf("missing path result = %+v", res)
	}

	path := filepath.Join(t.TempDir(), "dup.txt")
	writeToolsTestFile(t, path, "dup dup")
	res = tool.Execute(ctx, map[string]any{
		"file_path":  path,
		"old_string": "dup",
		"new_string": "x",
	})
	if !res.IsError || !strings.Contains(res.Output, "found 2 times") {
		t.Fatalf("duplicate match result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{
		"file_path":  path,
		"old_string": "missing",
		"new_string": "x",
	})
	if !res.IsError || res.Output != "Error: old_string not found in file" {
		t.Fatalf("missing old_string result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{
		"file_path":  filepath.Join(t.TempDir(), "missing.txt"),
		"old_string": "a",
		"new_string": "b",
	})
	if !res.IsError || !strings.Contains(res.Output, "file not found") {
		t.Fatalf("missing file result = %+v", res)
	}
}

func TestWriteFileToolCreatesDirectories(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "out.txt")
	cache := NewFileStateCache()
	tool := &WriteFileTool{FileStateCache: cache}

	res := tool.Execute(ctx, map[string]any{})
	if !res.IsError || res.Output != "Error: file_path is required" {
		t.Fatalf("missing path result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{"file_path": path, "content": "first"})
	if res.IsError || !strings.Contains(res.Output, "Successfully wrote") {
		t.Fatalf("write result = %+v", res)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first" {
		t.Fatalf("file content = %q, want %q", string(data), "first")
	}
	if ok, msg := cache.Check(path); !ok {
		t.Fatalf("cache after write = (%v, %q), want ok", ok, msg)
	}
}

func TestWriteFileToolRequiresReadBeforeOverwrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "existing.txt")
	writeToolsTestFile(t, path, "old")
	cache := NewFileStateCache()
	tool := &WriteFileTool{FileStateCache: cache}

	res := tool.Execute(ctx, map[string]any{"file_path": path, "content": "new"})
	if !res.IsError || !strings.Contains(res.Output, "has not been read yet") {
		t.Fatalf("unread overwrite result = %+v", res)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cache.Record(path, "old", info.ModTime().UnixMilli())
	res = tool.Execute(ctx, map[string]any{"file_path": path, "content": "new"})
	if res.IsError || !strings.Contains(res.Output, "Successfully wrote") {
		t.Fatalf("overwrite result = %+v", res)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new" {
		t.Fatalf("overwritten content = %q, want %q", string(data), "new")
	}
	if ok, msg := cache.Check(path); !ok {
		t.Fatalf("cache after overwrite = (%v, %q), want ok", ok, msg)
	}
}
