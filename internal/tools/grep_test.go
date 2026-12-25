package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestGrepTool(t *testing.T) {
	ctx := context.Background()
	tool := &GrepTool{}

	res := tool.Execute(ctx, map[string]any{})
	if !res.IsError || res.Output != "Error: pattern is required" {
		t.Fatalf("missing pattern result = %+v", res)
	}

	root := t.TempDir()
	writeToolsTestFile(t, filepath.Join(root, "a.go"), "package main\n// needle here\n")
	writeToolsTestFile(t, filepath.Join(root, "b.md"), "needle in docs\n")
	writeToolsTestFile(t, filepath.Join(root, "sub", "c.go"), "needle nested\n")

	res = tool.Execute(ctx, map[string]any{
		"pattern": "needle",
		"path":    root,
		"include": "*.go",
	})
	if res.IsError {
		t.Fatalf("grep error: %s", res.Output)
	}
	if !strings.Contains(res.Output, "a.go:2:// needle here") {
		t.Errorf("missing a.go match: %q", res.Output)
	}
	if !strings.Contains(res.Output, "c.go:1:needle nested") {
		t.Errorf("missing c.go match: %q", res.Output)
	}
	if strings.Contains(res.Output, "b.md") {
		t.Errorf("include filter should exclude b.md: %q", res.Output)
	}

	res = tool.Execute(ctx, map[string]any{"pattern": "nomatch", "path": root})
	if res.IsError || res.Output != "No matches found." {
		t.Fatalf("no-match result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{"pattern": "[", "path": root})
	if !res.IsError || !strings.Contains(res.Output, "invalid regex") {
		t.Fatalf("invalid regex result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{"pattern": "x", "path": filepath.Join(root, "missing")})
	if !res.IsError || !strings.Contains(res.Output, "path not found") {
		t.Fatalf("missing path result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{"pattern": "x", "path": filepath.Join(root, "b.md")})
	if !res.IsError || !strings.Contains(res.Output, "path not found") {
		t.Fatalf("file path result = %+v", res)
	}
}
