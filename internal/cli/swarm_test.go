package cli

import (
	"errors"
	"strings"
	"testing"

	"hyla/internal/proto"
)

func TestSwarmCLIDispatch(t *testing.T) {
	t.Setenv("HYLA_SESSION", "ses_1")
	t.Setenv("HYLA_PANE", "pane_1")
	t.Setenv("HYLA_SWARM", "")
	t.Setenv("HYLA_SWARM_MEMBER", "")

	var lastMethod string
	var initP proto.SwarmInitParams
	var addP proto.SwarmAddParams
	var postP proto.SwarmPostParams
	var boardP proto.SwarmBoardParams
	var waitP proto.SwarmWaitParams
	var killP proto.SwarmKillParams
	var ovP proto.SwarmOverviewParams
	var doneP proto.SwarmDoneParams

	call := func(method string, params, out any) error {
		lastMethod = method
		switch method {
		case "swarm.init":
			initP = params.(proto.SwarmInitParams)
			*out.(*proto.Swarm) = proto.Swarm{
				ID: "sw_abc", Title: initP.Title, Status: "active", CoordinatorPane: "pane_1",
				Members: []proto.SwarmMember{{Name: "coordinator", Role: "Coordinator", PaneID: "pane_1", State: "idle"}},
			}
		case "swarm.add":
			addP = params.(proto.SwarmAddParams)
			*out.(*proto.SwarmAddResult) = proto.SwarmAddResult{
				Swarm: proto.Swarm{ID: "sw_abc", Title: "Demo"},
				Added: []proto.SwarmMember{{Name: addP.Name, Role: addP.Role, Agent: addP.Agent, PaneID: "pane_2", Workspace: "worktree", Branch: "swarm/sw_abc/" + addP.Name}},
			}
		case "swarm.post":
			postP = params.(proto.SwarmPostParams)
			*out.(*proto.SwarmPostResult) = proto.SwarmPostResult{
				SwarmID: "sw_abc",
				Message: proto.SwarmMessage{Seq: 3, From: "coordinator", Body: postP.Body},
				Woken:   []string{"api"},
			}
		case "swarm.board":
			boardP = params.(proto.SwarmBoardParams)
			*out.(*proto.SwarmBoardResult) = proto.SwarmBoardResult{
				SwarmID: "sw_abc", HeadSeq: 3,
				Messages: []proto.SwarmMessage{{Seq: 3, From: "api", FromRole: "Backend", Body: "@coordinator done"}},
			}
		case "swarm.wait":
			waitP = params.(proto.SwarmWaitParams)
			*out.(*proto.SwarmWaitResult) = proto.SwarmWaitResult{SwarmID: "sw_abc", HeadSeq: 3, Reason: "message"}
		case "swarm.kill":
			killP = params.(proto.SwarmKillParams)
			*out.(*proto.SwarmKillResult) = proto.SwarmKillResult{Killed: []string{killP.Target}}
		case "swarm.overview":
			ovP = params.(proto.SwarmOverviewParams)
			*out.(*proto.SwarmOverviewResult) = proto.SwarmOverviewResult{SwarmID: "sw_abc", Markdown: "# Swarm: Demo\n", File: "/tmp/overview.md", PaneID: "pane_ov"}
		case "swarm.done":
			doneP = params.(proto.SwarmDoneParams)
			*out.(*proto.Swarm) = proto.Swarm{ID: "sw_abc", Status: "done", Seq: 4}
		default:
			t.Fatalf("unexpected method %s", method)
		}
		return nil
	}

	st := proto.State{Sessions: []proto.Session{{ID: "ses_1", Panes: []proto.Pane{{ID: "pane_1"}}}}}

	if err := runSwarm(call, st, []string{"init", "Refactor", "Auth", "--goal", "JWT migration"}); err != nil {
		t.Fatal(err)
	}
	if initP.Title != "Refactor Auth" || initP.Goal != "JWT migration" || initP.Pane != "pane_1" {
		t.Fatalf("init params: %+v", initP)
	}

	if err := runSwarm(call, st, []string{"add", "api", "--role", "Backend", "--agent", "codex", "--workspace", "worktree", "--files", "a.go,b.go", "--channels", "be", "Implement", "JWT"}); err != nil {
		t.Fatal(err)
	}
	if addP.Name != "api" || addP.Role != "Backend" || addP.Agent != "codex" || addP.Workspace != "worktree" || len(addP.Files) != 2 || len(addP.Channels) != 1 || addP.Brief != "Implement JWT" {
		t.Fatalf("add params: %+v", addP)
	}

	if err := runSwarm(call, st, []string{"send", "api", "check", "tests"}); err != nil {
		t.Fatal(err)
	}
	if postP.To != "api" || !postP.Wake || postP.Body != "check tests" {
		t.Fatalf("send params: %+v", postP)
	}

	if err := runSwarm(call, st, []string{"board", "--unread", "--channel", "be", "--peek", "--since", "1", "--limit", "5"}); err != nil {
		t.Fatal(err)
	}
	if !boardP.UnreadOnly || boardP.Channel != "be" || !boardP.Peek || boardP.Since != 1 || boardP.Limit != 5 {
		t.Fatalf("board params: %+v", boardP)
	}

	if err := runSwarm(call, st, []string{"wait", "--mentions", "--idle", "--worker", "api", "-t", "5s"}); err != nil {
		t.Fatal(err)
	}
	if !waitP.MentionsOnly || !waitP.WaitIdle || waitP.Worker != "api" || waitP.TimeoutMs != 5000 {
		t.Fatalf("wait params: %+v", waitP)
	}

	if err := runSwarm(call, st, []string{"overview", "--open"}); err != nil {
		t.Fatal(err)
	}
	if !ovP.OpenPane {
		t.Fatalf("overview params: %+v", ovP)
	}

	if err := runSwarm(call, st, []string{"kill", "api", "--remove-worktree", "--force"}); err != nil {
		t.Fatal(err)
	}
	if killP.Target != "api" || !killP.RemoveWorktree || !killP.Force {
		t.Fatalf("kill params: %+v", killP)
	}

	if err := runSwarm(call, st, []string{"done", "--keep-panes", "shipped"}); err != nil {
		t.Fatal(err)
	}
	if !doneP.KeepPanes || doneP.Summary != "shipped" || lastMethod != "swarm.done" {
		t.Fatalf("done params: %+v", doneP)
	}

	for _, bad := range []string{"", "unknown", "add", "post", "send api", "kill", "title"} {
		var args []string
		if bad != "" {
			args = strings.Fields(bad)
		}
		if err := runSwarm(call, st, args); !errors.Is(err, errUsage) {
			t.Errorf("args %q: want usage error, got %v", bad, err)
		}
	}
}
