package teams

import (
	"context"
	"strings"
	"testing"
)

func TestBuildTeammateAddendum(t *testing.T) {
	withoutOthers := BuildTeammateAddendum("alpha", "bob", nil)
	for _, want := range []string{
		`You are a member of team "alpha". Your name is "bob".`,
		`The lead is reachable as "lead".`,
		`SendMessage(to="lead", content=...)`,
		"Messages from the team arrive as system reminders",
	} {
		if !strings.Contains(withoutOthers, want) {
			t.Errorf("addendum missing %q", want)
		}
	}
	if strings.Contains(withoutOthers, "Other team members:") {
		t.Errorf("addendum without others should omit member list: %q", withoutOthers)
	}

	withOthers := BuildTeammateAddendum("alpha", "bob", []string{"carol", "dave"})
	if !strings.Contains(withOthers, "Other team members: carol, dave") {
		t.Errorf("addendum missing other members: %q", withOthers)
	}
}

func TestInjectPendingMessagesFormatsAndDrains(t *testing.T) {
	team := NewTeam("inject", ModeInProcess)
	if got := InjectPendingMessages(team, "alice"); got != "" {
		t.Fatalf("empty inbox = %q, want empty", got)
	}

	if err := team.MailBox.Send("alice", FileMailMessage{From: "lead", Text: "first"}); err != nil {
		t.Fatal(err)
	}
	if err := team.MailBox.Send("alice", FileMailMessage{From: "bob", Text: "second"}); err != nil {
		t.Fatal(err)
	}
	got := InjectPendingMessages(team, "alice")
	for _, want := range []string{"You have new messages:", "From lead: first", "From bob: second"} {
		if !strings.Contains(got, want) {
			t.Errorf("injected messages missing %q: %q", want, got)
		}
	}
	if left, err := team.MailBox.ReadUnread("alice"); err != nil || len(left) != 0 {
		t.Fatalf("inbox after inject = %v, err = %v; want drained", left, err)
	}
}

func TestTeamMemberLifecycle(t *testing.T) {
	team := NewTeam("life", ModeInProcess)
	if _, err := team.StartMember(context.Background(), "missing", "task"); err == nil {
		t.Fatal("StartMember for unknown member should error")
	}

	member := team.AddMember("alice", nil, nil, "anthropic")
	if member == nil || member.AgentRef == nil || member.Conv == nil || member.Active {
		t.Fatalf("added member = %+v", member)
	}

	ctx, cancel := context.WithCancel(context.Background())
	member.Cancel = cancel
	member.Active = true
	team.StopMember("alice")
	if member.Active {
		t.Fatal("member still active after StopMember")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("StopMember did not cancel member context")
	}
	team.StopMember("alice")
	team.StopMember("ghost")

	progress := NewTeammateProgress("alice", "life", "Thinking")
	member.Progress = progress
	if got := team.GetTeammateProgress(); len(got) != 1 || got[0] != progress {
		t.Fatalf("GetTeammateProgress = %+v, want [%p]", got, progress)
	}

	team.SendMessage("alice", LeadName, "done")
	msgs, err := team.MailBox.ReadUnread(LeadName)
	if err != nil {
		t.Fatalf("read lead inbox: %v", err)
	}
	if len(msgs) != 1 || msgs[0].From != "alice" || msgs[0].Text != "done" || msgs[0].Timestamp == "" {
		t.Fatalf("lead inbox = %+v", msgs)
	}
}

func TestTeamManagerProgressAndCloseAll(t *testing.T) {
	tm := NewTeamManager()
	t1 := tm.CreateTeam("t1", ModeInProcess)
	m1 := t1.AddMember("alice", nil, nil, "")
	m1.Progress = NewTeammateProgress("alice", "t1", "Thinking")
	t2 := tm.CreateTeam("t2", ModeInProcess)
	m2 := t2.AddMember("bob", nil, nil, "")
	m2.Progress = NewTeammateProgress("bob", "t2", "Working")
	m2.Active = true
	ctx, cancel := context.WithCancel(context.Background())
	m2.Cancel = cancel

	if got := tm.GetAllTeammateProgress(); len(got) != 2 {
		t.Fatalf("GetAllTeammateProgress len = %d, want 2", len(got))
	}
	tm.CloseAll()
	if len(tm.ListTeams()) != 0 {
		t.Fatalf("teams after CloseAll = %v, want empty", tm.ListTeams())
	}
	if got := tm.GetAllTeammateProgress(); len(got) != 0 {
		t.Fatalf("progress after CloseAll = %d, want 0", len(got))
	}
	if m2.Active {
		t.Fatal("member still active after CloseAll")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("CloseAll did not cancel member context")
	}
}
