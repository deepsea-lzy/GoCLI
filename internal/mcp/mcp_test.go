package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"gocli/internal/tools"
)

func TestContext7MCP(t *testing.T) {
	if os.Getenv("GOCLI_LIVE_TESTS") != "1" {
		t.Skip("live tests disabled; set GOCLI_LIVE_TESTS=1 to enable")
	}
	cfg := ServerConfig{
		Name:    "context7",
		Command: "npx",
		Args:    []string{"-y", "@upstash/context7-mcp"},
	}

	client := NewClient(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	t.Log("Connecting to context7 MCP server...")
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect failed: %v", err)
	}
	defer client.Close()
	t.Log("Connected successfully")

	t.Log("Listing tools...")
	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	t.Logf("Got %d tools:", len(tools))
	for _, tool := range tools {
		t.Logf("  - %s: %s", tool.Name, tool.Description)
	}

	if len(tools) == 0 {
		t.Fatal("No tools returned")
	}

	t.Logf("Input schema: %+v", tools[0].InputSchema)

	t.Log("Calling resolve-library-id with 'bubbles'...")
	text, isError, err := client.CallTool(ctx, "resolve-library-id", map[string]any{
		"query":       "charmbracelet/bubbles",
		"libraryName": "bubbles",
	})
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}
	t.Logf("isError: %v", isError)
	t.Logf("Result: %s", truncate(text, 500))

	wrapper := &MCPToolWrapper{
		serverName: "context7",
		toolDef:    tools[0],
		client:     client,
	}
	t.Logf("Sanitized tool name: %s", wrapper.Name())

	schema := wrapper.Schema()
	t.Logf("Schema name: %s", schema["name"])
	t.Logf("Schema has description: %v", schema["description"] != nil && schema["description"] != "")
	inputSchema, ok := schema["input_schema"].(map[string]any)
	if !ok {
		t.Fatalf("input_schema is not map[string]any, got %T", schema["input_schema"])
	}
	t.Logf("input_schema type field: %v", inputSchema["type"])
	t.Logf("input_schema has properties: %v", inputSchema["properties"] != nil)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + fmt.Sprintf("... (%d bytes total)", len(s))
}

func TestServerConfigHelpers(t *testing.T) {
	stdio := &ServerConfig{Command: "server"}
	if !stdio.IsStdio() {
		t.Fatal("command-based config should be stdio")
	}
	if (&ServerConfig{}).IsStdio() {
		t.Fatal("empty config should not be stdio")
	}

	cases := map[string]string{
		"":       "http",
		"http":   "http",
		"stream": "http",
		"sse":    "sse",
		"SSE":    "sse",
	}
	for transport, want := range cases {
		cfg := &ServerConfig{Transport: transport}
		if got := cfg.transportKind(); got != want {
			t.Errorf("transportKind(%q) = %q, want %q", transport, got, want)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestNewHTTPClientHeaders(t *testing.T) {
	if got := newHTTPClient(nil); got != http.DefaultClient {
		t.Fatal("empty headers should return http.DefaultClient")
	}

	t.Setenv("MCP_TOKEN", "secret-token")
	client := newHTTPClient(map[string]string{
		"Authorization": "Bearer ${MCP_TOKEN}",
		"X-Static":      "value",
	})
	var captured *http.Request
	client.Transport.(*headerRoundTripper).base = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		captured = req
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})

	req, err := http.NewRequest(http.MethodGet, "https://example.invalid/mcp", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if _, err := client.Do(req); err != nil {
		t.Fatalf("do request: %v", err)
	}
	if captured == nil {
		t.Fatal("transport was not called")
	}
	if got := captured.Header.Get("Authorization"); got != "Bearer secret-token" {
		t.Fatalf("Authorization = %q, want expanded env var", got)
	}
	if got := captured.Header.Get("X-Static"); got != "value" {
		t.Fatalf("X-Static = %q, want value", got)
	}
	if req.Header.Get("Authorization") != "" {
		t.Fatal("original request should not be mutated")
	}
}

func TestClientConnectRequiresTransport(t *testing.T) {
	client := NewClient(ServerConfig{Name: "missing"})
	err := client.Connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "neither command nor url configured") {
		t.Fatalf("Connect error = %v, want transport error", err)
	}
	client.Close()
}

func connectTestSession(t *testing.T) (*sdk.ClientSession, func()) {
	t.Helper()
	ctx := context.Background()
	server := sdk.NewServer(&sdk.Implementation{Name: "test-server", Version: "v0.0.1"}, &sdk.ServerOptions{
		Instructions: "test server instructions",
	})
	objectSchema := map[string]any{"type": "object"}
	server.AddTool(&sdk.Tool{
		Name:        "echo",
		Description: "Echo back text",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"text": map[string]any{"type": "string"}},
		},
	}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		var args struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
			return nil, err
		}
		return &sdk.CallToolResult{Content: []sdk.Content{
			&sdk.TextContent{Text: args.Text},
			&sdk.TextContent{Text: "second"},
		}}, nil
	})
	server.AddTool(&sdk.Tool{Name: "empty", InputSchema: objectSchema}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{}, nil
	})
	server.AddTool(&sdk.Tool{Name: "fail", InputSchema: objectSchema}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{
			Content: []sdk.Content{&sdk.TextContent{Text: "boom"}},
			IsError: true,
		}, nil
	})

	t1, t2 := sdk.NewInMemoryTransports()
	ss, err := server.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	cs, err := client.Connect(ctx, t2, nil)
	if err != nil {
		ss.Close()
		t.Fatalf("client connect: %v", err)
	}
	return cs, func() {
		cs.Close()
		ss.Close()
	}
}

func TestClientListAndCallTools(t *testing.T) {
	ctx := context.Background()
	session, cleanup := connectTestSession(t)
	defer cleanup()
	client := NewClient(ServerConfig{Name: "local"})
	client.session = session

	toolDefs, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(toolDefs) != 3 {
		t.Fatalf("tool count = %d, want 3", len(toolDefs))
	}

	text, isError, err := client.CallTool(ctx, "echo", map[string]any{"text": "hello"})
	if err != nil {
		t.Fatalf("CallTool echo: %v", err)
	}
	if isError || text != "hello\nsecond" {
		t.Fatalf("CallTool echo = %q, isError=%v; want joined text", text, isError)
	}

	text, isError, err = client.CallTool(ctx, "empty", nil)
	if err != nil {
		t.Fatalf("CallTool empty: %v", err)
	}
	if isError || text != "(no output)" {
		t.Fatalf("CallTool empty = %q, isError=%v", text, isError)
	}

	text, isError, err = client.CallTool(ctx, "fail", nil)
	if err != nil {
		t.Fatalf("CallTool fail: %v", err)
	}
	if !isError || text != "boom" {
		t.Fatalf("CallTool fail = %q, isError=%v; want boom/isError", text, isError)
	}

	if _, _, err := client.CallTool(ctx, "missing", nil); err == nil {
		t.Fatal("CallTool missing should return an error")
	}
}

func TestMCPToolWrapper(t *testing.T) {
	ctx := context.Background()
	session, cleanup := connectTestSession(t)
	defer cleanup()
	client := NewClient(ServerConfig{Name: "local"})
	client.session = session
	toolDefs, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	byName := make(map[string]*sdk.Tool, len(toolDefs))
	for _, td := range toolDefs {
		byName[td.Name] = td
	}

	wrapper := &MCPToolWrapper{serverName: "my-server", toolDef: byName["echo"], client: client}
	if got := wrapper.Name(); got != "mcp__my_server__echo" {
		t.Fatalf("Name() = %q, want sanitized name", got)
	}
	if wrapper.Description() != "Echo back text" {
		t.Fatalf("Description() = %q", wrapper.Description())
	}
	if wrapper.Category() != tools.CategoryCommand {
		t.Fatalf("Category() = %v, want command", wrapper.Category())
	}
	if !wrapper.ShouldDefer() {
		t.Fatal("ShouldDefer() = false, want true")
	}
	schema := wrapper.Schema()
	if schema["name"] != "mcp__my_server__echo" || schema["description"] != "Echo back text" {
		t.Fatalf("Schema metadata = %v", schema)
	}
	if _, ok := schema["input_schema"].(map[string]any); !ok {
		t.Fatalf("input_schema type = %T, want map[string]any", schema["input_schema"])
	}

	result := wrapper.Execute(ctx, map[string]any{"text": "hi"})
	if result.IsError || result.Output != "hi\nsecond" {
		t.Fatalf("Execute echo = %+v", result)
	}

	emptyWrapper := &MCPToolWrapper{serverName: "my-server", toolDef: &sdk.Tool{Name: "nil-schema"}, client: client}
	emptySchema := emptyWrapper.Schema()
	inputSchema, ok := emptySchema["input_schema"].(map[string]any)
	if !ok || inputSchema["type"] != "object" {
		t.Fatalf("nil input schema = %v, want empty object schema", emptySchema["input_schema"])
	}
}

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"plain_name":       "plain_name",
		"my-server.v2":     "my_server_v2",
		"with space/slash": "with_space_slash",
	}
	for in, want := range cases {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestManagerConnectAllReportsErrors(t *testing.T) {
	mgr := NewManager()
	mgr.LoadConfigs([]ServerConfig{{Name: "broken"}})
	registry := tools.NewRegistry()
	errs := mgr.RegisterAllTools(context.Background(), registry)
	if len(errs) != 1 || !strings.Contains(errs[0], "MCP server 'broken'") {
		t.Fatalf("errors = %v, want one broken-server error", errs)
	}
	mgr.Shutdown()
}
