package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeAgentDefinition(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseAgentFileValidationErrors(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "missing description",
			content: "---\nname: no-desc\n---\nbody",
			want:    "missing required field 'description'",
		},
		{
			name:    "invalid memory",
			content: "---\nname: bad-memory\ndescription: test\nmemory: global\n---\nbody",
			want:    "invalid memory scope 'global'",
		},
		{
			name:    "invalid isolation",
			content: "---\nname: bad-isolation\ndescription: test\nisolation: container\n---\nbody",
			want:    "invalid isolation mode 'container'",
		},
		{
			name:    "invalid yaml",
			content: "---\nname: [\n---\nbody",
			want:    "parse frontmatter",
		},
	}
	for _, tc := range cases {
		path := writeAgentDefinition(t, tc.content)
		if _, err := ParseAgentFile(path); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: ParseAgentFile error = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestParseAgentFileTrimsModelAndDefaultValidationModes(t *testing.T) {
	path := writeAgentDefinition(t, "---\nname: trimmed\ndescription: test\nmodel: \"  inherit  \"\n---\n  body  ")
	def, err := ParseAgentFile(path)
	if err != nil {
		t.Fatalf("ParseAgentFile: %v", err)
	}
	if def.Model != "inherit" {
		t.Fatalf("Model = %q, want inherit", def.Model)
	}
	if def.SystemPrompt != "body" {
		t.Fatalf("SystemPrompt = %q, want trimmed body", def.SystemPrompt)
	}
}
