package skills

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gocli/internal/conversation"
	"gocli/internal/tools"
)

func TestParseFrontmatterOnlySkillYAML(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "skill.yaml"), []byte("name: yaml-skill\ndescription: from yaml\nmode: fork\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "prompt.md"), []byte("yaml prompt body"), 0o644)

	skill, err := parseFrontmatterOnly(dir)
	if err != nil {
		t.Fatalf("parseFrontmatterOnly: %v", err)
	}
	if skill.Meta.Name != "yaml-skill" || skill.Meta.Description != "from yaml" {
		t.Errorf("meta = %+v", skill.Meta)
	}
	if skill.Meta.ForkContext != "none" {
		t.Errorf("fork skill should default ForkContext to none, got %q", skill.Meta.ForkContext)
	}
	if !skill.IsDirectory || skill.BodyLoaded || skill.PromptBody != "" {
		t.Errorf("phase-1 fields wrong: %+v", skill)
	}

	if err := loadSkillBody(skill); err != nil {
		t.Fatalf("loadSkillBody: %v", err)
	}
	if skill.PromptBody != "yaml prompt body" || !skill.BodyLoaded {
		t.Errorf("body = %q loaded=%v", skill.PromptBody, skill.BodyLoaded)
	}
}

func TestParseFrontmatterOnlyErrors(t *testing.T) {
	if _, err := parseFrontmatterOnly(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no skill.yaml or SKILL.md") {
		t.Fatalf("missing manifest error = %v", err)
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "skill.yaml"), []byte("name: [broken"), 0o644)
	if _, err := parseFrontmatterOnly(dir); err == nil || !strings.Contains(err.Error(), "parse skill.yaml") {
		t.Fatalf("invalid yaml error = %v", err)
	}
}

func TestLoadSkillBodyMissingPrompt(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "skill.yaml"), []byte("name: no-prompt\n"), 0o644)
	skill := &Skill{Meta: SkillMeta{Name: "no-prompt"}, SourceDir: dir, IsDirectory: true}
	if err := loadSkillBody(skill); err == nil || !strings.Contains(err.Error(), "read prompt.md") {
		t.Fatalf("missing prompt.md error = %v", err)
	}
}

func TestLoadSkillFromBytesDefaults(t *testing.T) {
	skill, err := loadSkillFromBytes("My Skill", []byte("# Heading\n\nFirst real description line\nsecond"))
	if err != nil {
		t.Fatalf("loadSkillFromBytes: %v", err)
	}
	if skill.Meta.Name != "My Skill" {
		t.Errorf("name fallback = %q, want My Skill", skill.Meta.Name)
	}
	if skill.Meta.Description != "First real description line" {
		t.Errorf("description fallback = %q", skill.Meta.Description)
	}
	if skill.Meta.Mode != "inline" {
		t.Errorf("mode default = %q, want inline", skill.Meta.Mode)
	}

	fork, err := loadSkillFromBytes("forky", []byte("---\ncontext: fork\n---\nbody"))
	if err != nil {
		t.Fatalf("loadSkillFromBytes fork: %v", err)
	}
	if !fork.Meta.IsFork() || fork.Meta.Mode != "fork" || fork.Meta.ForkContext != "none" {
		t.Errorf("fork defaults = %+v", fork.Meta)
	}
}

func TestSplitFrontmatterPlainContent(t *testing.T) {
	meta, body := splitFrontmatter("plain body text")
	if meta.Name != "" || body != "plain body text" {
		t.Errorf("meta=%+v body=%q", meta, body)
	}
}

func TestCatalogReload(t *testing.T) {
	work := t.TempDir()
	dir := writeSkillDir(t, filepath.Join(work, ".gocli", "skills"), "reload-me",
		"name: reload-me\ndescription: v1 desc", "body v1")

	cat := LoadCatalog(work)
	skill, err := cat.GetFull("reload-me")
	if err != nil {
		t.Fatalf("GetFull v1: %v", err)
	}
	if !strings.Contains(skill.PromptBody, "body v1") {
		t.Fatalf("v1 body = %q", skill.PromptBody)
	}

	os.WriteFile(filepath.Join(dir, "SKILL.md"),
		[]byte("---\nname: reload-me\ndescription: v2 desc\n---\n\nbody v2"), 0o644)
	cat.Reload(work)

	skill2, err := cat.GetFull("reload-me")
	if err != nil {
		t.Fatalf("GetFull v2: %v", err)
	}
	if !strings.Contains(skill2.PromptBody, "body v2") || skill2.Meta.Description != "v2 desc" {
		t.Errorf("after Reload: body=%q desc=%q", skill2.PromptBody, skill2.Meta.Description)
	}
	if cat.Get("commit") == nil {
		t.Error("Reload dropped builtin skills")
	}
}

func TestCatalogGetFullUnknown(t *testing.T) {
	cat := NewCatalog()
	skill, err := cat.GetFull("missing")
	if err == nil || skill != nil || !strings.Contains(err.Error(), "unknown skill") {
		t.Fatalf("GetFull unknown: skill=%v err=%v", skill, err)
	}
}

func TestCatalogGetFullKeepsStaleBodyOnLoadError(t *testing.T) {
	work := t.TempDir()
	dir := writeSkillDir(t, filepath.Join(work, ".gocli", "skills"), "sticky",
		"name: sticky\ndescription: sticky skill", "sticky body")

	cat := LoadCatalog(work)
	if _, err := cat.GetFull("sticky"); err != nil {
		t.Fatalf("GetFull first: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "SKILL.md")); err != nil {
		t.Fatalf("remove SKILL.md: %v", err)
	}
	skill2, err := cat.GetFull("sticky")
	if err == nil {
		t.Fatal("expected reload error after removing SKILL.md")
	}
	if skill2 == nil || skill2.PromptBody != "sticky body" {
		t.Errorf("stale body should be preserved: %+v", skill2)
	}
}

func TestRegisterDirectoryToolsBuiltin(t *testing.T) {
	cat := LoadCatalog(t.TempDir())
	skill, err := cat.GetFull("backend-interview")
	if err != nil {
		t.Fatalf("GetFull: %v", err)
	}
	if !skill.IsDirectory {
		t.Fatal("backend-interview should be a directory skill")
	}

	reg := tools.NewRegistry()
	count, err := RegisterDirectoryTools(skill, reg)
	if err != nil {
		t.Fatalf("RegisterDirectoryTools: %v", err)
	}
	if count != 1 || reg.Get("parse_resume") == nil {
		t.Errorf("count=%d parse_resume=%v", count, reg.Get("parse_resume"))
	}

	count2, err := RegisterDirectoryTools(skill, reg)
	if err != nil {
		t.Fatalf("second RegisterDirectoryTools: %v", err)
	}
	if count2 != 0 {
		t.Errorf("already registered tool should be skipped, count=%d", count2)
	}
}

func TestRegisterDirectoryToolsUnknownAndInvalid(t *testing.T) {
	dir := t.TempDir()

	unknownDir := filepath.Join(dir, "unknown-tool")
	os.MkdirAll(unknownDir, 0o755)
	os.WriteFile(filepath.Join(unknownDir, "tool.json"),
		[]byte(`[{"name":"not_compiled","description":"x","input_schema":{"type":"object"}}]`), 0o644)
	count, err := RegisterDirectoryTools(&Skill{
		Meta: SkillMeta{Name: "unknown-tool"}, SourceDir: unknownDir, IsDirectory: true,
	}, tools.NewRegistry())
	if err != nil {
		t.Fatalf("unknown factory should be skipped silently: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}

	badDir := filepath.Join(dir, "bad-tool")
	os.MkdirAll(badDir, 0o755)
	os.WriteFile(filepath.Join(badDir, "tool.json"), []byte("not json"), 0o644)
	if _, err := RegisterDirectoryTools(&Skill{
		Meta: SkillMeta{Name: "bad-tool"}, SourceDir: badDir, IsDirectory: true,
	}, tools.NewRegistry()); err == nil || !strings.Contains(err.Error(), "parse tool.json") {
		t.Fatalf("invalid tool.json error = %v", err)
	}
}

func TestParseToolJSONFallbacks(t *testing.T) {
	dir := t.TempDir()
	schemas, err := parseToolJSON(&Skill{Meta: SkillMeta{Name: "backend-interview"}, SourceDir: dir})
	if err != nil {
		t.Fatalf("parseToolJSON builtin fallback: %v", err)
	}
	if len(schemas) != 1 || schemas[0].Name != "parse_resume" {
		t.Errorf("builtin fallback schemas = %+v", schemas)
	}

	schemas, err = parseToolJSON(&Skill{Meta: SkillMeta{Name: "no-tools"}, SourceDir: dir})
	if err != nil {
		t.Fatalf("parseToolJSON no tools: %v", err)
	}
	if len(schemas) != 0 {
		t.Errorf("expected no schemas, got %+v", schemas)
	}
}

func TestLoadSkillToolMetadata(t *testing.T) {
	tool := &LoadSkillTool{}
	if tool.Name() != "LoadSkill" {
		t.Errorf("Name = %q", tool.Name())
	}
	if tool.Category() != tools.CategoryRead {
		t.Errorf("Category = %v", tool.Category())
	}
	if !strings.Contains(tool.Description(), "Activate a Skill") {
		t.Errorf("Description = %q", tool.Description())
	}
	schema := tool.Schema()
	if schema["name"] != "LoadSkill" {
		t.Errorf("schema name = %v", schema["name"])
	}
	input, _ := schema["input_schema"].(map[string]any)
	required, _ := input["required"].([]string)
	if len(required) != 1 || required[0] != "name" {
		t.Errorf("required = %v", required)
	}
}

func TestLoadSkillToolEdgeCases(t *testing.T) {
	ctx := context.Background()
	reg := tools.NewRegistry()
	host := newStubHost(reg)

	cat := NewCatalog()
	cat.Register(&Skill{Meta: SkillMeta{Name: "empty", Mode: "inline"}}, "builtin")
	tool := &LoadSkillTool{Catalog: cat, Host: host}

	if res := tool.Execute(ctx, map[string]any{}); !res.IsError || !strings.Contains(res.Output, "name is required") {
		t.Errorf("missing name result = %+v", res)
	}
	if res := (&LoadSkillTool{}).Execute(ctx, map[string]any{"name": "x"}); !res.IsError || !strings.Contains(res.Output, "not wired") {
		t.Errorf("unwired result = %+v", res)
	}
	if res := tool.Execute(ctx, map[string]any{"name": "missing"}); !res.IsError || !strings.Contains(res.Output, "unknown skill: missing") {
		t.Errorf("unknown result = %+v", res)
	}
	if res := tool.Execute(ctx, map[string]any{"name": "empty"}); !res.IsError || !strings.Contains(res.Output, "empty body") {
		t.Errorf("empty body result = %+v", res)
	}
}

func TestLoadSkillToolRegistersDirectoryTools(t *testing.T) {
	cat := LoadCatalog(t.TempDir())
	reg := tools.NewRegistry()
	host := newStubHost(reg)
	tool := &LoadSkillTool{Catalog: cat, Host: host}

	res := tool.Execute(context.Background(), map[string]any{"name": "backend-interview"})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Output)
	}
	if !strings.Contains(res.Output, "1 specialized tools registered") {
		t.Errorf("confirmation = %q", res.Output)
	}
	if reg.Get("parse_resume") == nil {
		t.Error("parse_resume tool was not registered")
	}
	if host.activated["backend-interview"] == "" {
		t.Error("backend-interview body was not activated")
	}
}

func TestParseResumeToolMetadata(t *testing.T) {
	tool := &parseResumeTool{schema: ToolSchema{
		Name:        "parse_resume",
		Description: "Parse a resume file into structured signals",
		InputSchema: map[string]any{"type": "object"},
	}}
	if tool.Name() != "parse_resume" {
		t.Errorf("Name = %q", tool.Name())
	}
	if tool.Description() != "Parse a resume file into structured signals" {
		t.Errorf("Description = %q", tool.Description())
	}
	if tool.Category() != tools.CategoryRead {
		t.Errorf("Category = %v", tool.Category())
	}
	schema := tool.Schema()
	if schema["name"] != "parse_resume" || schema["description"] != "Parse a resume file into structured signals" {
		t.Errorf("schema = %+v", schema)
	}
	if _, ok := schema["input_schema"]; !ok {
		t.Error("schema missing input_schema")
	}
}

func TestParseResumeToolExecute(t *testing.T) {
	ctx := context.Background()
	tool := &parseResumeTool{schema: ToolSchema{
		Name: "parse_resume", Description: "Parse", InputSchema: map[string]any{"type": "object"},
	}}

	if res := tool.Execute(ctx, map[string]any{}); !res.IsError || !strings.Contains(res.Output, "file_path is required") {
		t.Errorf("missing file_path result = %+v", res)
	}
	if res := tool.Execute(ctx, map[string]any{"file_path": filepath.Join(t.TempDir(), "missing.txt")}); !res.IsError || !strings.Contains(res.Output, "read resume") {
		t.Errorf("missing file result = %+v", res)
	}

	path := filepath.Join(t.TempDir(), "resume.txt")
	content := "8 years of experience\n- Built Go services on Kubernetes\n- Designed Python data pipeline with Kafka\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write resume: %v", err)
	}
	res := tool.Execute(ctx, map[string]any{"file_path": path})
	if res.IsError {
		t.Fatalf("unexpected error: %s", res.Output)
	}
	var sig resumeSignal
	if err := json.Unmarshal([]byte(res.Output), &sig); err != nil {
		t.Fatalf("unmarshal output: %v\n%s", err, res.Output)
	}
	if sig.YearsOfExperience != 8 {
		t.Errorf("years = %d, want 8", sig.YearsOfExperience)
	}
	if len(sig.Projects) != 2 {
		t.Errorf("projects = %v, want 2 entries", sig.Projects)
	}
	for _, want := range []string{"Go", "Kubernetes", "Python", "Kafka"} {
		if !slices.Contains(sig.TechStack, want) {
			t.Errorf("tech stack %v missing %q", sig.TechStack, want)
		}
	}
}

func TestExtractResumeSignal(t *testing.T) {
	sig := extractResumeSignal("Senior Backend Engineer\n8 years experience\n- Built distributed payment platform with Go\n- 12345678\n1. Led migration to Docker and PostgreSQL\n")
	if sig.YearsOfExperience != 8 {
		t.Errorf("years = %d, want 8", sig.YearsOfExperience)
	}
	if len(sig.Projects) != 2 {
		t.Errorf("projects = %v, want 2 entries (short line skipped)", sig.Projects)
	}
	for _, want := range []string{"Go", "Docker", "PostgreSQL"} {
		if !slices.Contains(sig.TechStack, want) {
			t.Errorf("tech stack %v missing %q", sig.TechStack, want)
		}
	}
}

func TestExtractResumeSignalCapsProjects(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("5 yrs of backend work\n")
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&sb, "- Project number %d with detailed description\n", i)
	}
	sig := extractResumeSignal(sb.String())
	if sig.YearsOfExperience != 5 {
		t.Errorf("years = %d, want 5", sig.YearsOfExperience)
	}
	if len(sig.Projects) != 8 {
		t.Errorf("projects capped at 8, got %d", len(sig.Projects))
	}
}

func TestRunInlineClearsFilterWhenNoAllowedTools(t *testing.T) {
	host := newStubHost(tools.NewRegistry())
	host.filterAllow = func(string) bool { return true }
	skill := &Skill{Meta: SkillMeta{Name: "no-filter", Mode: "inline"}, PromptBody: "body"}

	if _, err := RunInline(context.Background(), skill, "", host); err != nil {
		t.Fatalf("RunInline: %v", err)
	}
	if host.filterAllow != nil {
		t.Error("filter should be cleared when skill declares no allowed tools")
	}
	if host.activated["no-filter"] != "body" {
		t.Errorf("activated = %+v", host.activated)
	}
}

func TestBuildForkSeedFullAndShortRecent(t *testing.T) {
	parent := []conversation.Message{
		{Role: "user", Content: "a"},
		{Role: "assistant", Content: "b"},
		{Role: "user", Content: "c"},
	}

	full := buildForkSeed("full", parent)
	if len(full) != 3 || full[0].Content != "a" {
		t.Fatalf("full seed = %+v", full)
	}
	full[0].Content = "changed"
	if parent[0].Content != "a" {
		t.Error("full seed must be a copy, not alias parent slice")
	}

	recent := buildForkSeed("recent", parent)
	if len(recent) != 3 || recent[0].Content != "a" {
		t.Errorf("short recent seed = %+v", recent)
	}

	if got := buildForkSeed("none", parent); got != nil {
		t.Errorf("none seed = %+v, want nil", got)
	}
}

func TestInstallSkillToolMetadataAndExecute(t *testing.T) {
	tool := &InstallSkillTool{InstallRoot: t.TempDir()}
	if tool.Name() != "InstallSkill" {
		t.Errorf("Name = %q", tool.Name())
	}
	if tool.Category() != tools.CategoryWrite {
		t.Errorf("Category = %v", tool.Category())
	}
	if !strings.Contains(tool.Description(), "Download and install a Skill") {
		t.Errorf("Description = %q", tool.Description())
	}
	schema := tool.Schema()
	if schema["name"] != "InstallSkill" {
		t.Errorf("schema name = %v", schema["name"])
	}
	input, _ := schema["input_schema"].(map[string]any)
	required, _ := input["required"].([]string)
	if len(required) != 1 || required[0] != "url" {
		t.Errorf("required = %v", required)
	}

	ctx := context.Background()
	if res := tool.Execute(ctx, map[string]any{}); !res.IsError || !strings.Contains(res.Output, "url is required") {
		t.Errorf("missing url result = %+v", res)
	}
	if res := tool.Execute(ctx, map[string]any{"url": "ftp://example.com/x"}); !res.IsError || !strings.Contains(res.Output, "only http(s) URLs are supported") {
		t.Errorf("bad scheme result = %+v", res)
	}
	if res := tool.Execute(ctx, map[string]any{"url": "https://www.skills.sh/owner/repo/.hidden"}); !res.IsError || !strings.Contains(res.Output, "install failed") || !strings.Contains(res.Output, "cannot start with '.'") {
		t.Errorf("invalid skill name result = %+v", res)
	}
}

func TestNewFetcherDefaults(t *testing.T) {
	f := newFetcher()
	if f.apiBase != "https://api.github.com" {
		t.Errorf("apiBase = %q", f.apiBase)
	}
	if f.client == nil || f.client.Timeout != httpTimeout {
		t.Errorf("client = %+v, want timeout %v", f.client, httpTimeout)
	}
}

func TestFetchBlobPaths(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			io.WriteString(w, "hello")
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	f := &fetcher{client: srv.Client()}

	if _, err := f.fetchBlob(contentEntry{Name: "big.bin", Path: "big.bin", Size: maxFileSize + 1}); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("too large error = %v", err)
	}
	if _, err := f.fetchBlob(contentEntry{Name: "x.txt", Path: "x.txt"}); err == nil || !strings.Contains(err.Error(), "no download_url") {
		t.Errorf("missing download_url error = %v", err)
	}
	if _, err := f.fetchBlob(contentEntry{Name: "b.txt", Path: "b.txt", Encoding: "base64", Content: "%%%"}); err == nil || !strings.Contains(err.Error(), "decode base64") {
		t.Errorf("bad base64 error = %v", err)
	}
	data, err := f.fetchBlob(contentEntry{Name: "ok.txt", Path: "ok.txt", Size: 5, DownloadURL: srv.URL + "/ok"})
	if err != nil {
		t.Fatalf("download ok: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("downloaded data = %q, want hello", string(data))
	}
	if _, err := f.fetchBlob(contentEntry{Name: "bad.txt", Path: "bad.txt", Size: 5, DownloadURL: srv.URL + "/bad"}); err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Errorf("download error status = %v", err)
	}
}

func TestListContentsErrorPaths(t *testing.T) {
	src := &SkillSource{Owner: "foo", Repo: "bar", Ref: "main", Subpath: "skills/x"}
	cases := []struct {
		name    string
		status  int
		body    string
		wantErr string
		wantLen int
	}{
		{"forbidden", http.StatusForbidden, "rate limited", "forbidden", 0},
		{"not_found", http.StatusNotFound, "{}", "returned 404", 0},
		{"empty_body", http.StatusOK, "", "empty body", 0},
		{"invalid_object", http.StatusOK, "not-json", "parse file metadata", 0},
		{"invalid_array", http.StatusOK, "[{bad}]", "parse dir listing", 0},
		{"single_object", http.StatusOK, `{"name":"SKILL.md","path":"skills/x/SKILL.md","type":"file"}`, "", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			f := &fetcher{client: srv.Client(), apiBase: srv.URL}
			entries, err := f.listContents(src, "skills/x")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(entries) != tc.wantLen {
				t.Errorf("entries = %d, want %d", len(entries), tc.wantLen)
			}
		})
	}
}

func TestInstallWithNilSourceAndSuspiciousEntry(t *testing.T) {
	f := &fetcher{client: http.DefaultClient, apiBase: "http://127.0.0.1:1"}
	if _, err := installWith(f, nil, t.TempDir()); err == nil || !strings.Contains(err.Error(), "nil source") {
		t.Fatalf("nil source error = %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entries := []contentEntry{{
			Name: "../evil.md", Path: "skills/sample/../evil.md", Type: "file",
			Size: 1, Encoding: "base64", Content: base64.StdEncoding.EncodeToString([]byte("x")),
		}}
		json.NewEncoder(w).Encode(entries)
	}))
	defer srv.Close()

	src := &SkillSource{Owner: "foo", Repo: "bar", Ref: "main", Subpath: "skills/sample", Name: "sample"}
	root := t.TempDir()
	if _, err := installWith(&fetcher{client: srv.Client(), apiBase: srv.URL}, src, root); err == nil || !strings.Contains(err.Error(), "suspicious entry name") {
		t.Fatalf("suspicious entry error = %v", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Errorf("staging not cleaned up, root has %d entries", len(entries))
	}
}

func TestInstallWithFileCountLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entries := make([]contentEntry, maxFileCount+1)
		for i := range entries {
			name := fmt.Sprintf("f%03d.txt", i)
			entries[i] = contentEntry{
				Name: name, Path: "skills/many/" + name, Type: "file",
				Size: 1, Encoding: "base64", Content: base64.StdEncoding.EncodeToString([]byte("x")),
			}
		}
		json.NewEncoder(w).Encode(entries)
	}))
	defer srv.Close()

	src := &SkillSource{Owner: "foo", Repo: "bar", Ref: "main", Subpath: "skills/many", Name: "many"}
	root := t.TempDir()
	if _, err := installWith(&fetcher{client: srv.Client(), apiBase: srv.URL}, src, root); err == nil || !strings.Contains(err.Error(), "file count limit") {
		t.Fatalf("file count limit error = %v", err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Errorf("staging not cleaned up, root has %d entries", len(entries))
	}
}

func TestInstallReplacesExistingDir(t *testing.T) {
	srv := fakeGitHub(t)
	defer srv.Close()

	root := t.TempDir()
	stale := filepath.Join(root, "sample", "stale.txt")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatalf("mkdir stale: %v", err)
	}
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	src := &SkillSource{Owner: "foo", Repo: "bar", Ref: "main", Subpath: "skills/sample", Name: "sample"}
	rep, err := installWith(&fetcher{client: srv.Client(), apiBase: srv.URL}, src, root)
	if err != nil {
		t.Fatalf("installWith: %v", err)
	}
	if rep.SkillName != "sample" {
		t.Errorf("SkillName = %q", rep.SkillName)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale file should be removed on reinstall, stat err = %v", err)
	}
}

func TestBuiltinToolJSONUnknown(t *testing.T) {
	if data := BuiltinToolJSON("does-not-exist"); data != nil {
		t.Errorf("unknown builtin should return nil, got %q", string(data))
	}
	if len(LoadBuiltins()) == 0 {
		t.Error("LoadBuiltins returned no skills")
	}
}
