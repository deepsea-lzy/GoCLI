package tui

import (
	"gocli/internal/agent"
	"gocli/internal/agents"
	"gocli/internal/mcp"
	"gocli/internal/tools"
)

type agentEventMsg struct {
	event agent.AgentEvent
	ch    <-chan agent.AgentEvent
}

type agentDoneMsg struct {
	ch <-chan agent.AgentEvent
}

type agentErrMsg struct{ err error }

type agentReadyMsg struct {
	ch <-chan agent.AgentEvent
}

type mailboxPollMsg struct{}

type mcpReadyMsg struct{ result mcp.ConnectResult }

type compactDoneMsg struct {
	message string
	err     error
}

type forkSkillDoneMsg struct {
	name   string
	result string
	err    error
}

type initSingleProviderMsg struct{}

type askUserMsg struct {
	req tools.AskUserRequest
}

type subAgentProgressMsg struct {
	progress agents.SubAgentProgress
}

type resizeDebounceMsg struct {
	seq int
}
