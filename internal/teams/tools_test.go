package teams

import (
	"context"
	"strings"
	"testing"
)

func TestSendMessageToolValidation(t *testing.T) {
	ctx := context.Background()
	tool := &SendMessageTool{TeamMgr: NewTeamManager(), SenderName: "alice"}

	res := tool.Execute(ctx, map[string]any{"to": "bob"})
	if !res.IsError || !strings.Contains(res.Output, "'to' and 'content' are required") {
		t.Fatalf("missing content result = %+v", res)
	}
	res = tool.Execute(ctx, map[string]any{"content": "hi"})
	if !res.IsError || !strings.Contains(res.Output, "'to' and 'content' are required") {
		t.Fatalf("missing recipient result = %+v", res)
	}
}

func TestSendMessageToolRoutesToTeammate(t *testing.T) {
	tm := NewTeamManager()
	team := tm.CreateTeam("demo", ModeInProcess)
	team.AddMember("alice", nil, nil, "")
	team.AddMember("bob", nil, nil, "")

	tool := &SendMessageTool{TeamMgr: tm, SenderName: "alice"}
	res := tool.Execute(context.Background(), map[string]any{"to": "bob", "content": "check the tests"})
	if res.IsError || !strings.Contains(res.Output, "Message sent to bob") {
		t.Fatalf("send result = %+v", res)
	}
	msgs, err := team.MailBox.ReadUnread("bob")
	if err != nil {
		t.Fatalf("read bob inbox: %v", err)
	}
	if len(msgs) != 1 || msgs[0].From != "alice" || msgs[0].Text != "check the tests" {
		t.Fatalf("bob inbox = %+v", msgs)
	}
}

func TestSendMessageToolUnknownRecipient(t *testing.T) {
	tm := NewTeamManager()
	team := tm.CreateTeam("demo", ModeInProcess)
	team.AddMember("bob", nil, nil, "")

	tool := &SendMessageTool{TeamMgr: tm, SenderName: "ghost"}
	res := tool.Execute(context.Background(), map[string]any{"to": "nobody", "content": "hi"})
	if !res.IsError || !strings.Contains(res.Output, "recipient 'nobody' not found in any team") {
		t.Fatalf("unknown recipient result = %+v", res)
	}
}

func TestTeamCreateTool(t *testing.T) {
	ctx := context.Background()
	tm := NewTeamManager()
	tool := &TeamCreateTool{TeamMgr: tm}

	res := tool.Execute(ctx, map[string]any{})
	if !res.IsError || !strings.Contains(res.Output, "team_name is required") {
		t.Fatalf("missing team name result = %+v", res)
	}

	res = tool.Execute(ctx, map[string]any{"team_name": "alpha", "description": "ship it"})
	if res.IsError {
		t.Fatalf("create error = %q", res.Output)
	}
	if !strings.Contains(res.Output, `Team "alpha" created (mode: in-process)`) || !strings.Contains(res.Output, "Description: ship it") {
		t.Fatalf("create output = %q", res.Output)
	}
	team := tm.GetTeam("alpha")
	if team == nil || team.Mode != ModeInProcess {
		t.Fatalf("created team = %+v", team)
	}

	res = tool.Execute(ctx, map[string]any{"team_name": "alpha"})
	if res.IsError || !strings.Contains(res.Output, `Team "alpha-2" created`) {
		t.Fatalf("duplicate create result = %+v", res)
	}
	if tm.GetTeam("alpha-2") == nil {
		t.Fatal("duplicate team was not created with suffixed name")
	}
}

func TestTeamDeleteTool(t *testing.T) {
	ctx := context.Background()
	tm := NewTeamManager()
	tool := &TeamDeleteTool{TeamMgr: tm}

	res := tool.Execute(ctx, map[string]any{})
	if !res.IsError || !strings.Contains(res.Output, "team_name is required") {
		t.Fatalf("missing team name result = %+v", res)
	}
	res = tool.Execute(ctx, map[string]any{"team_name": "missing"})
	if !res.IsError || !strings.Contains(res.Output, "team 'missing' not found") {
		t.Fatalf("missing team result = %+v", res)
	}

	team := tm.CreateTeam("ops", ModeInProcess)
	team.AddMember("alice", nil, nil, "")
	team.AddMember("bob", nil, nil, "")
	res = tool.Execute(ctx, map[string]any{"team_name": "ops"})
	if res.IsError || !strings.Contains(res.Output, "Stopped 2 member(s)") {
		t.Fatalf("delete result = %+v", res)
	}
	if tm.GetTeam("ops") != nil {
		t.Fatal("team still exists after delete")
	}
}

func TestIsCoordinatorTool(t *testing.T) {
	for _, name := range []string{"Agent", "SendMessage", "TaskCreate", "TeamCreate", "ReadFile", "Bash"} {
		if !IsCoordinatorTool(name) {
			t.Errorf("IsCoordinatorTool(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"WriteFile", "EditFile", "mcp__x__y", ""} {
		if IsCoordinatorTool(name) {
			t.Errorf("IsCoordinatorTool(%q) = true, want false", name)
		}
	}
}
