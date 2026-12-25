package llm

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"gocli/internal/config"
	"gocli/internal/conversation"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go"
)

func TestNewClientDispatch(t *testing.T) {
	tests := []struct {
		protocol string
		check    func(Client) bool
	}{
		{"anthropic", func(c Client) bool { _, ok := c.(*anthropicClient); return ok }},
		{"openai", func(c Client) bool { _, ok := c.(*openaiClient); return ok }},
		{"openai-compat", func(c Client) bool { _, ok := c.(*openaiCompatClient); return ok }},
	}

	for _, tt := range tests {
		client, err := NewClient(&config.ProviderConfig{
			Protocol: tt.protocol,
			BaseURL:  "https://api.example.com",
			APIKey:   "test-key",
			Model:    "test-model",
		}, "system")
		if err != nil {
			t.Fatalf("NewClient(%q) error: %v", tt.protocol, err)
		}
		if !tt.check(client) {
			t.Errorf("NewClient(%q) returned %T", tt.protocol, client)
		}
	}

	if _, err := NewClient(&config.ProviderConfig{Protocol: "unknown"}, "system"); err == nil {
		t.Fatal("unknown protocol should return an error")
	} else if !strings.Contains(err.Error(), "unknown protocol") {
		t.Errorf("unexpected unknown protocol error: %v", err)
	}
}

func TestNewClientMissingAPIKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")

	for _, protocol := range []string{"anthropic", "openai", "openai-compat"} {
		_, err := NewClient(&config.ProviderConfig{
			Protocol: protocol,
			BaseURL:  "https://api.example.com",
			Model:    "test-model",
		}, "system")
		var authErr *AuthenticationError
		if !errors.As(err, &authErr) {
			t.Errorf("NewClient(%q) error = %T %v, want *AuthenticationError", protocol, err, err)
		}
	}
}

func TestResolveContextWindowNilConfig(t *testing.T) {
	ResolveContextWindow(t.Context(), nil)
}

func TestErrorMessages(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{&LLMError{Message: "llm"}, "llm"},
		{&AuthenticationError{Message: "auth"}, "auth"},
		{&RateLimitError{Message: "rate"}, "rate"},
		{&NetworkError{Message: "network"}, "network"},
		{&ContextTooLongError{Message: "context"}, "context"},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("%T.Error() = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestBuildAnthropicMessages(t *testing.T) {
	messages := []conversation.Message{
		{Role: "user", Content: "first"},
		{Role: "user", Content: "second"},
		{
			Role:           "assistant",
			Content:        "answer",
			ThinkingBlocks: []conversation.ThinkingBlock{{Thinking: "hmm", Signature: "sig"}},
			ToolUses: []conversation.ToolUseBlock{{
				ToolUseID: "call_1",
				ToolName:  "read_file",
				Arguments: map[string]any{"path": "a.txt"},
			}},
		},
		{
			Role: "user",
			ToolResults: []conversation.ToolResultBlock{
				{ToolUseID: "call_1", Content: "file body", IsError: false},
				{ToolUseID: "call_2", Content: "failed", IsError: true},
			},
		},
		{Role: "user", Content: "after tool"},
		{Role: "assistant"},
	}

	got := buildAnthropicMessages(messages)
	if len(got) != 5 {
		t.Fatalf("message count = %d, want 5", len(got))
	}

	if got[0].Role != anthropic.MessageParamRoleUser || len(got[0].Content) != 2 {
		t.Fatalf("consecutive user messages should merge: %+v", got[0])
	}
	if got[0].Content[0].OfText == nil || got[0].Content[0].OfText.Text != "first" {
		t.Errorf("first merged text = %+v", got[0].Content[0].OfText)
	}
	if got[0].Content[1].OfText == nil || got[0].Content[1].OfText.Text != "second" {
		t.Errorf("second merged text = %+v", got[0].Content[1].OfText)
	}

	assistant := got[1]
	if assistant.Role != anthropic.MessageParamRoleAssistant || len(assistant.Content) != 3 {
		t.Fatalf("assistant message = %+v", assistant)
	}
	if assistant.Content[0].OfThinking == nil || assistant.Content[0].OfThinking.Thinking != "hmm" || assistant.Content[0].OfThinking.Signature != "sig" {
		t.Errorf("thinking block = %+v", assistant.Content[0].OfThinking)
	}
	if assistant.Content[1].OfText == nil || assistant.Content[1].OfText.Text != "answer" {
		t.Errorf("assistant text block = %+v", assistant.Content[1].OfText)
	}
	toolUse := assistant.Content[2].OfToolUse
	if toolUse == nil || toolUse.ID != "call_1" || toolUse.Name != "read_file" {
		t.Errorf("tool use block = %+v", toolUse)
	}
	if toolUse != nil && !reflect.DeepEqual(toolUse.Input, map[string]any{"path": "a.txt"}) {
		t.Errorf("tool use input = %#v", toolUse.Input)
	}

	toolResults := got[2]
	if toolResults.Role != anthropic.MessageParamRoleUser || len(toolResults.Content) != 2 {
		t.Fatalf("tool result message = %+v", toolResults)
	}
	firstResult := toolResults.Content[0].OfToolResult
	if firstResult == nil || firstResult.ToolUseID != "call_1" || firstResult.IsError.Value {
		t.Errorf("first tool result = %+v", firstResult)
	}
	if firstResult != nil && len(firstResult.Content) == 1 && firstResult.Content[0].OfText != nil {
		if firstResult.Content[0].OfText.Text != "file body" {
			t.Errorf("first tool result content = %q", firstResult.Content[0].OfText.Text)
		}
	}
	secondResult := toolResults.Content[1].OfToolResult
	if secondResult == nil || secondResult.ToolUseID != "call_2" || !secondResult.IsError.Valid() || !secondResult.IsError.Value {
		t.Errorf("second tool result = %+v", secondResult)
	}

	if got[3].Role != anthropic.MessageParamRoleUser || len(got[3].Content) != 1 {
		t.Fatalf("user message after tool results = %+v", got[3])
	}
	if got[3].Content[0].OfText == nil || got[3].Content[0].OfText.Text != "after tool" {
		t.Errorf("user text after tool results = %+v", got[3].Content[0].OfText)
	}

	if got[4].Role != anthropic.MessageParamRoleAssistant || len(got[4].Content) != 1 {
		t.Fatalf("empty assistant message = %+v", got[4])
	}
	if got[4].Content[0].OfText == nil || got[4].Content[0].OfText.Text != "" {
		t.Errorf("empty assistant fallback block = %+v", got[4].Content[0].OfText)
	}
}

func TestMarkLastUserTailForCache(t *testing.T) {
	t.Run("text", func(t *testing.T) {
		messages := []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock("first")),
			anthropic.NewAssistantMessage(anthropic.NewTextBlock("answer")),
			anthropic.NewUserMessage(anthropic.NewTextBlock("second")),
		}
		markLastUserTailForCache(messages)
		if messages[2].Content[0].OfText.CacheControl.Type == "" {
			t.Error("last user text block should have cache control")
		}
		if messages[0].Content[0].OfText.CacheControl.Type != "" {
			t.Error("earlier user message should not have cache control")
		}
	})

	t.Run("tool_result", func(t *testing.T) {
		messages := []anthropic.MessageParam{anthropic.NewUserMessage(
			anthropic.NewToolResultBlock("call_1", "result", false),
		)}
		markLastUserTailForCache(messages)
		if messages[0].Content[0].OfToolResult.CacheControl.Type == "" {
			t.Error("last tool result block should have cache control")
		}
	})

	t.Run("no_user_message", func(t *testing.T) {
		messages := []anthropic.MessageParam{
			anthropic.NewAssistantMessage(anthropic.NewTextBlock("answer")),
		}
		markLastUserTailForCache(messages)
	})

	t.Run("empty_user_message", func(t *testing.T) {
		messages := []anthropic.MessageParam{{Role: anthropic.MessageParamRoleUser}}
		markLastUserTailForCache(messages)
	})
}

func TestClassifyAnthropicError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantType   any
		wantSubstr string
	}{
		{
			name:       "context_too_long_status",
			err:        newAnthropicAPIError(t, http.StatusRequestEntityTooLarge, "", `{"error":{"type":"invalid_request_error","message":"too large"}}`),
			wantType:   &ContextTooLongError{},
			wantSubstr: "Context too long",
		},
		{
			name:       "context_too_long_message",
			err:        newAnthropicAPIError(t, http.StatusBadRequest, "", `{"error":{"type":"invalid_request_error","message":"prompt is too long"}}`),
			wantType:   &ContextTooLongError{},
			wantSubstr: "Context too long",
		},
		{
			name:       "authentication",
			err:        newAnthropicAPIError(t, http.StatusUnauthorized, "", `{"error":{"type":"authentication_error","message":"bad key"}}`),
			wantType:   &AuthenticationError{},
			wantSubstr: "Invalid API key",
		},
		{
			name:       "rate_limit_with_retry_after",
			err:        newAnthropicAPIError(t, http.StatusTooManyRequests, "12", `{"error":{"type":"rate_limit_error","message":"slow down"}}`),
			wantType:   &RateLimitError{},
			wantSubstr: "Retry after 12s",
		},
		{
			name:       "rate_limit_without_retry_after",
			err:        newAnthropicAPIError(t, http.StatusTooManyRequests, "", `{"error":{"type":"rate_limit_error","message":"slow down"}}`),
			wantType:   &RateLimitError{},
			wantSubstr: "Please wait",
		},
		{
			name:       "api_error",
			err:        newAnthropicAPIError(t, http.StatusInternalServerError, "", `{"error":{"type":"api_error","message":"boom"}}`),
			wantType:   &LLMError{},
			wantSubstr: "API error (500)",
		},
		{
			name:       "network_error",
			err:        errors.New("dial tcp failed"),
			wantType:   &NetworkError{},
			wantSubstr: "Network error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyAnthropicError(tt.err)
			assertErrorType(t, got, tt.wantType)
			if !strings.Contains(got.Error(), tt.wantSubstr) {
				t.Errorf("error = %q, want substring %q", got.Error(), tt.wantSubstr)
			}
			if rateErr, ok := got.(*RateLimitError); ok && tt.name == "rate_limit_with_retry_after" {
				if rateErr.RetryAfter != "12" {
					t.Errorf("RetryAfter = %q, want 12", rateErr.RetryAfter)
				}
			}
		})
	}
}

func TestClassifyOpenAIError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantType   any
		wantSubstr string
	}{
		{
			name:       "context_too_long_status",
			err:        newOpenAIAPIError(t, http.StatusRequestEntityTooLarge, "", `{"message":"too large"}`),
			wantType:   &ContextTooLongError{},
			wantSubstr: "Context too long",
		},
		{
			name:       "context_too_long_code",
			err:        newOpenAIAPIError(t, http.StatusBadRequest, "", `{"message":"bad request","code":"context_length_exceeded"}`),
			wantType:   &ContextTooLongError{},
			wantSubstr: "Context too long",
		},
		{
			name:       "context_too_long_message",
			err:        newOpenAIAPIError(t, http.StatusBadRequest, "", `{"message":"This model's maximum context length exceeded"}`),
			wantType:   &ContextTooLongError{},
			wantSubstr: "Context too long",
		},
		{
			name:       "authentication",
			err:        newOpenAIAPIError(t, http.StatusUnauthorized, "", `{"message":"bad key"}`),
			wantType:   &AuthenticationError{},
			wantSubstr: "Invalid API key",
		},
		{
			name:       "rate_limit_with_retry_after",
			err:        newOpenAIAPIError(t, http.StatusTooManyRequests, "7", `{"message":"slow down"}`),
			wantType:   &RateLimitError{},
			wantSubstr: "Retry after 7s",
		},
		{
			name:       "rate_limit_without_retry_after",
			err:        newOpenAIAPIError(t, http.StatusTooManyRequests, "", `{"message":"slow down"}`),
			wantType:   &RateLimitError{},
			wantSubstr: "Please wait",
		},
		{
			name:       "api_error",
			err:        newOpenAIAPIError(t, http.StatusBadRequest, "", `{"message":"invalid field"}`),
			wantType:   &LLMError{},
			wantSubstr: "API error (400)",
		},
		{
			name:       "network_error",
			err:        errors.New("connection reset"),
			wantType:   &NetworkError{},
			wantSubstr: "Network error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyOpenAIError(tt.err)
			assertErrorType(t, got, tt.wantType)
			if !strings.Contains(got.Error(), tt.wantSubstr) {
				t.Errorf("error = %q, want substring %q", got.Error(), tt.wantSubstr)
			}
			if rateErr, ok := got.(*RateLimitError); ok && tt.name == "rate_limit_with_retry_after" {
				if rateErr.RetryAfter != "7" {
					t.Errorf("RetryAfter = %q, want 7", rateErr.RetryAfter)
				}
			}
		})
	}
}

func TestContainsContextLengthError(t *testing.T) {
	tests := []struct {
		msg  string
		want bool
	}{
		{"context_length_exceeded", true},
		{"CONTEXT_LENGTH_EXCEEDED", true},
		{"This model's maximum context length is 8192 tokens", true},
		{"PROMPT IS TOO LONG", true},
		{"invalid api key", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := containsContextLengthError(tt.msg); got != tt.want {
			t.Errorf("containsContextLengthError(%q) = %v, want %v", tt.msg, got, tt.want)
		}
	}
}

func TestBuildOpenAIInput(t *testing.T) {
	messages := []conversation.Message{
		{
			Role:           "assistant",
			Content:        "answer",
			ThinkingBlocks: []conversation.ThinkingBlock{{Thinking: "reasoning", Signature: "rs_1"}},
			ToolUses: []conversation.ToolUseBlock{{
				ToolUseID: "call_1",
				ToolName:  "read_file",
				Arguments: map[string]any{"path": "a.txt"},
			}},
		},
		{
			Role: "user",
			ToolResults: []conversation.ToolResultBlock{
				{ToolUseID: "call_1", Content: "file body"},
				{ToolUseID: "call_2", Content: "failed"},
			},
		},
		{Role: "user", Content: "question"},
	}

	got := buildOpenAIInput(messages)
	if len(got) != 6 {
		t.Fatalf("input item count = %d, want 6", len(got))
	}

	if got[0].OfReasoning == nil || got[0].OfReasoning.ID != "rs_1" || len(got[0].OfReasoning.Summary) != 1 {
		t.Errorf("reasoning item = %+v", got[0].OfReasoning)
	}
	if got[1].OfMessage == nil || got[1].OfMessage.Role != "assistant" || got[1].OfMessage.Content.OfString.Value != "answer" {
		t.Errorf("assistant message item = %+v", got[1].OfMessage)
	}
	call := got[2].OfFunctionCall
	if call == nil || call.CallID != "call_1" || call.Name != "read_file" || call.Arguments != `{"path":"a.txt"}` {
		t.Errorf("function call item = %+v", call)
	}
	for i, want := range []conversation.ToolResultBlock{
		{ToolUseID: "call_1", Content: "file body"},
		{ToolUseID: "call_2", Content: "failed"},
	} {
		output := got[3+i].OfFunctionCallOutput
		if output == nil || output.CallID != want.ToolUseID || output.Output != want.Content {
			t.Errorf("tool output %d = %+v", i, output)
		}
	}
	if got[5].OfMessage == nil || got[5].OfMessage.Role != "user" || got[5].OfMessage.Content.OfString.Value != "question" {
		t.Errorf("user message item = %+v", got[5].OfMessage)
	}
}

func TestBuildChatCompletionMessages(t *testing.T) {
	messages := []conversation.Message{
		{Role: "user", Content: "hello"},
		{
			Role: "assistant",
			ToolUses: []conversation.ToolUseBlock{{
				ToolUseID: "call_1",
				ToolName:  "read_file",
				Arguments: map[string]any{"path": "a.txt"},
			}},
		},
		{
			Role: "user",
			ToolResults: []conversation.ToolResultBlock{
				{ToolUseID: "call_1", Content: "file body"},
				{ToolUseID: "call_2", Content: "failed"},
			},
		},
		{Role: "assistant", Content: "done"},
		{Role: "user", Content: "next"},
	}

	got := buildChatCompletionMessages("system prompt", messages)
	if len(got) != 7 {
		t.Fatalf("message count = %d, want 7", len(got))
	}
	if got[0].OfSystem == nil || got[0].OfSystem.Content.OfString.Value != "system prompt" {
		t.Errorf("system message = %+v", got[0].OfSystem)
	}
	if got[1].OfUser == nil || got[1].OfUser.Content.OfString.Value != "hello" {
		t.Errorf("user message = %+v", got[1].OfUser)
	}

	assistant := got[2].OfAssistant
	if assistant == nil || len(assistant.ToolCalls) != 1 {
		t.Fatalf("assistant tool message = %+v", assistant)
	}
	if assistant.Content.OfString.Valid() {
		t.Error("assistant tool message without content should not set content")
	}
	call := assistant.ToolCalls[0]
	if call.ID != "call_1" || call.Function.Name != "read_file" || call.Function.Arguments != `{"path":"a.txt"}` {
		t.Errorf("tool call = %+v", call)
	}

	for i, want := range []conversation.ToolResultBlock{
		{ToolUseID: "call_1", Content: "file body"},
		{ToolUseID: "call_2", Content: "failed"},
	} {
		toolMsg := got[3+i].OfTool
		if toolMsg == nil || toolMsg.ToolCallID != want.ToolUseID || toolMsg.Content.OfString.Value != want.Content {
			t.Errorf("tool message %d = %+v", i, toolMsg)
		}
	}
	if got[5].OfAssistant == nil || got[5].OfAssistant.Content.OfString.Value != "done" {
		t.Errorf("plain assistant message = %+v", got[5].OfAssistant)
	}
	if got[6].OfUser == nil || got[6].OfUser.Content.OfString.Value != "next" {
		t.Errorf("final user message = %+v", got[6].OfUser)
	}

	withoutSystem := buildChatCompletionMessages("", []conversation.Message{{Role: "user", Content: "only user"}})
	if len(withoutSystem) != 1 || withoutSystem[0].OfUser == nil {
		t.Errorf("empty system prompt should be omitted: %+v", withoutSystem)
	}
}

func newAnthropicAPIError(t *testing.T, status int, retryAfter, body string) *anthropic.Error {
	t.Helper()
	header := make(http.Header)
	if retryAfter != "" {
		header.Set("Retry-After", retryAfter)
	}
	apiErr := &anthropic.Error{
		StatusCode: status,
		Request:    httptest.NewRequest(http.MethodPost, "https://api.example.com/v1/messages", nil),
		Response:   &http.Response{StatusCode: status, Header: header},
	}
	if err := apiErr.UnmarshalJSON([]byte(body)); err != nil {
		t.Fatalf("unmarshal anthropic error: %v", err)
	}
	return apiErr
}

func newOpenAIAPIError(t *testing.T, status int, retryAfter, body string) *openai.Error {
	t.Helper()
	header := make(http.Header)
	if retryAfter != "" {
		header.Set("Retry-After", retryAfter)
	}
	apiErr := &openai.Error{
		StatusCode: status,
		Request:    httptest.NewRequest(http.MethodPost, "https://api.example.com/v1/responses", nil),
		Response:   &http.Response{StatusCode: status, Header: header},
	}
	if err := apiErr.UnmarshalJSON([]byte(body)); err != nil {
		t.Fatalf("unmarshal openai error: %v", err)
	}
	return apiErr
}

func assertErrorType(t *testing.T, got error, want any) {
	t.Helper()
	switch want.(type) {
	case *LLMError:
		var target *LLMError
		if !errors.As(got, &target) {
			t.Errorf("error = %T %v, want *LLMError", got, got)
		}
	case *AuthenticationError:
		var target *AuthenticationError
		if !errors.As(got, &target) {
			t.Errorf("error = %T %v, want *AuthenticationError", got, got)
		}
	case *RateLimitError:
		var target *RateLimitError
		if !errors.As(got, &target) {
			t.Errorf("error = %T %v, want *RateLimitError", got, got)
		}
	case *NetworkError:
		var target *NetworkError
		if !errors.As(got, &target) {
			t.Errorf("error = %T %v, want *NetworkError", got, got)
		}
	case *ContextTooLongError:
		var target *ContextTooLongError
		if !errors.As(got, &target) {
			t.Errorf("error = %T %v, want *ContextTooLongError", got, got)
		}
	default:
		t.Fatalf("unsupported expected error type %T", want)
	}
}
