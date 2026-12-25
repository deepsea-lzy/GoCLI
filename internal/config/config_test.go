package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gocli/internal/hooks"
)

func writeConfigFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestProviderConfigTokensAndAPIKeys(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env-anthropic")
	t.Setenv("OPENAI_API_KEY", "env-openai")

	cases := []struct {
		name string
		cfg  ProviderConfig
		want int
	}{
		{"explicit", ProviderConfig{MaxOutputTokens: 1234}, 1234},
		{"thinking default", ProviderConfig{Thinking: true}, 64000},
		{"plain default", ProviderConfig{}, 8192},
	}
	for _, tc := range cases {
		if got := tc.cfg.GetMaxOutputTokens(); got != tc.want {
			t.Errorf("%s: GetMaxOutputTokens() = %d, want %d", tc.name, got, tc.want)
		}
	}

	keyCases := []struct {
		name string
		cfg  ProviderConfig
		want string
	}{
		{"explicit key wins", ProviderConfig{Protocol: "openai", APIKey: "explicit"}, "explicit"},
		{"anthropic env", ProviderConfig{Protocol: "anthropic"}, "env-anthropic"},
		{"openai env", ProviderConfig{Protocol: "openai"}, "env-openai"},
		{"openai-compat env", ProviderConfig{Protocol: "openai-compat"}, "env-openai"},
		{"unknown protocol", ProviderConfig{Protocol: "other"}, ""},
	}
	for _, tc := range keyCases {
		if got := tc.cfg.ResolveAPIKey(); got != tc.want {
			t.Errorf("%s: ResolveAPIKey() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestValidateProviders(t *testing.T) {
	var cfg AppConfig
	if err := validateProviders(&cfg); err == nil || !strings.Contains(err.Error(), "At least one provider") {
		t.Fatalf("empty providers error = %v", err)
	}

	cfg = AppConfig{Providers: []ProviderConfig{{}}}
	if err := validateProviders(&cfg); err == nil || !strings.Contains(err.Error(), "missing fields: name, protocol, base_url, model") {
		t.Fatalf("missing fields error = %v", err)
	}

	cfg = AppConfig{Providers: []ProviderConfig{
		{Name: "ok", Protocol: "anthropic", BaseURL: "https://example.invalid", Model: "claude"},
		{Name: "bad", Protocol: "gemini", BaseURL: "https://example.invalid", Model: "gemini"},
	}}
	if err := validateProviders(&cfg); err == nil || !strings.Contains(err.Error(), "Provider #2: invalid protocol 'gemini'") {
		t.Fatalf("invalid protocol error = %v", err)
	}

	cfg = AppConfig{Providers: []ProviderConfig{{Name: "ok", Protocol: "openai-compat", BaseURL: "https://example.invalid", Model: "model"}}}
	if err := validateProviders(&cfg); err != nil {
		t.Fatalf("valid providers error = %v", err)
	}
}

func TestMergeConfig(t *testing.T) {
	base := &AppConfig{
		Providers:      []ProviderConfig{{Name: "base"}},
		PermissionMode: "default",
		MCPServers:     []MCPServerConfig{{Name: "alpha", Command: "old"}},
		Hooks:          []hooks.Hook{{ID: "base"}},
	}
	override := &AppConfig{
		PermissionMode: "acceptEdits",
		MCPServers: []MCPServerConfig{
			{Name: "alpha", Command: "new"},
			{Name: "beta", URL: "https://example.invalid/mcp"},
		},
		Hooks: []hooks.Hook{{ID: "override"}},
	}

	merged := mergeConfig(base, override)
	if len(merged.Providers) != 1 || merged.Providers[0].Name != "base" {
		t.Fatalf("providers = %+v, want base provider retained", merged.Providers)
	}
	if merged.PermissionMode != "acceptEdits" {
		t.Fatalf("permission mode = %q, want acceptEdits", merged.PermissionMode)
	}
	if len(merged.MCPServers) != 2 || merged.MCPServers[0].Command != "new" || merged.MCPServers[1].Name != "beta" {
		t.Fatalf("mcp servers = %+v", merged.MCPServers)
	}
	if len(merged.Hooks) != 2 || merged.Hooks[0].ID != "base" || merged.Hooks[1].ID != "override" {
		t.Fatalf("hooks = %+v", merged.Hooks)
	}

	withProviders := &AppConfig{Providers: []ProviderConfig{{Name: "override"}}}
	merged = mergeConfig(base, withProviders)
	if len(merged.Providers) != 1 || merged.Providers[0].Name != "override" {
		t.Fatalf("providers override = %+v", merged.Providers)
	}
}

func TestLoadConfigExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	writeConfigFile(t, path, `providers:
  - name: test
    protocol: openai-compat
    base_url: https://example.invalid/v1
    model: test-model
permission_mode: plan
mcp_servers:
  - name: local
    command: helper
`)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if len(cfg.Providers) != 1 || cfg.Providers[0].Name != "test" || cfg.Providers[0].Model != "test-model" {
		t.Fatalf("providers = %+v", cfg.Providers)
	}
	if cfg.PermissionMode != "plan" {
		t.Fatalf("permission mode = %q, want plan", cfg.PermissionMode)
	}
	if len(cfg.MCPServers) != 1 || cfg.MCPServers[0].Name != "local" {
		t.Fatalf("mcp servers = %+v", cfg.MCPServers)
	}

	badYAML := filepath.Join(dir, "bad.yaml")
	writeConfigFile(t, badYAML, "providers: [")
	if _, err := LoadConfig(badYAML); err == nil || !strings.Contains(err.Error(), "Failed to parse config") {
		t.Fatalf("invalid YAML error = %v", err)
	}

	missingFields := filepath.Join(dir, "missing.yaml")
	writeConfigFile(t, missingFields, "providers:\n  - name: only-name\n")
	if _, err := LoadConfig(missingFields); err == nil || !strings.Contains(err.Error(), "missing fields: protocol, base_url, model") {
		t.Fatalf("missing fields error = %v", err)
	}
}

func TestLoadConfigLayers(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(workDir)

	writeConfigFile(t, filepath.Join(home, ".gocli", "config.yaml"), `providers:
  - name: global
    protocol: anthropic
    base_url: https://example.invalid
    model: claude
permission_mode: default
mcp_servers:
  - name: alpha
    command: old
hooks:
  - id: global-hook
    event: session_start
    action:
      type: prompt
      message: global
`)
	writeConfigFile(t, filepath.Join(workDir, ".gocli", "config.yaml"), `permission_mode: acceptEdits
mcp_servers:
  - name: alpha
    command: new
  - name: beta
    url: https://example.invalid/mcp
hooks:
  - id: project-hook
    event: pre_tool_use
    action:
      type: prompt
      message: project
`)
	writeConfigFile(t, filepath.Join(workDir, ".gocli", "config.local.yaml"), `permission_mode: plan
hooks:
  - id: local-hook
    event: turn_start
    action:
      type: prompt
      message: local
`)

	cfg, err := LoadConfig("")
	if err != nil {
		t.Fatalf("LoadConfig layers: %v", err)
	}
	if len(cfg.Providers) != 1 || cfg.Providers[0].Name != "global" {
		t.Fatalf("providers = %+v, want global provider retained", cfg.Providers)
	}
	if cfg.PermissionMode != "plan" {
		t.Fatalf("permission mode = %q, want plan", cfg.PermissionMode)
	}
	if len(cfg.MCPServers) != 2 || cfg.MCPServers[0].Command != "new" || cfg.MCPServers[1].Name != "beta" {
		t.Fatalf("mcp servers = %+v", cfg.MCPServers)
	}
	if len(cfg.Hooks) != 3 || cfg.Hooks[0].ID != "global-hook" || cfg.Hooks[1].ID != "project-hook" || cfg.Hooks[2].ID != "local-hook" {
		t.Fatalf("hooks = %+v", cfg.Hooks)
	}
}

func TestLoadConfigNoFile(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	workDir := filepath.Join(root, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(workDir)

	if _, err := LoadConfig(""); err == nil || !strings.Contains(err.Error(), "No config file found") {
		t.Fatalf("missing config error = %v", err)
	}
}
