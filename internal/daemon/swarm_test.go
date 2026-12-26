package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestSwarmInitAutoInitAndRosterValidation(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID

	pn := d.findPane(coordPane)
	pn.mu.Lock()
	pn.info.Agent = "claude"
	pn.mu.Unlock()

	// Invalid and reserved member names must fail before spawning anything.
	for _, bad := range []string{"", "ALL", "all", "coordinator", "coordinator-1", "BadName", "a/b"} {
		if _, err := d.swarmAdd(proto.SwarmAddParams{
			Session: ses.ID,
			Pane:    coordPane,
			Name:    bad,
			Command: []string{"cat"},
		}); err == nil {
			t.Errorf("expected error for invalid/reserved name %q", bad)
		}
	}

	// Explicit init, then idempotent re-init updates title/goal without replacing ID.
	sw1, err := d.swarmInit(proto.SwarmInitParams{
		Session: ses.ID,
		Pane:    coordPane,
		Title:   "Auth Migration",
		Goal:    "Move sessions to JWT",
	})
	if err != nil {
		t.Fatalf("swarmInit: %v", err)
	}
	if sw1.Status != proto.SwarmStatusActive || sw1.CoordinatorPane != coordPane || sw1.CoordinatorAgent != "claude" {
		t.Fatalf("unexpected swarm: %+v", sw1)
	}
	if len(sw1.Members) != 1 || sw1.Members[0].Name != proto.SwarmMemberCoordinator {
		t.Fatalf("unexpected initial members: %+v", sw1.Members)
	}

	sw2, err := d.swarmInit(proto.SwarmInitParams{
		Session: ses.ID,
		Pane:    coordPane,
		Title:   "Auth Migration v2",
	})
	if err != nil {
		t.Fatalf("idempotent swarmInit: %v", err)
	}
	if sw2.ID != sw1.ID || sw2.Title != "Auth Migration v2" || sw2.Goal != "Move sessions to JWT" {
		t.Fatalf("expected same swarm with updated title, got %+v", sw2)
	}

	// Auto-init works on a second session when calling swarmAdd directly.
	ses2, err := d.create(proto.CreateParams{Project: "sw2", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses2.ID) })
	addRes, err := d.swarmAdd(proto.SwarmAddParams{
		Session: ses2.ID,
		Pane:    ses2.Panes[0].ID,
		Name:    "helper",
		Role:    "Verifier",
		Agent:   "codex",
		Brief:   "Run tests",
		Command: []string{"cat"},
	})
	if err != nil {
		t.Fatalf("auto-init swarmAdd: %v", err)
	}
	if addRes.Swarm.ID == sw1.ID || len(addRes.Added) != 1 || addRes.Added[0].Name != "helper" {
		t.Fatalf("unexpected auto-init result: %+v", addRes)
	}
}

func TestSwarmMultiRoleAddShardWorktreeAndClaims(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID

	sw, err := d.swarmInit(proto.SwarmInitParams{
		Session: ses.ID,
		Pane:    coordPane,
		Title:   "Fullstack Feature",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Add worker with inherit workspace + claimed files.
	r1, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm:   sw.ID,
		Name:    "backend",
		Role:    "Backend Engineer",
		Agent:   "claude",
		Files:   []string{"internal/api/*"},
		Brief:   "Build endpoints",
		Command: []string{"cat"},
	})
	if err != nil {
		t.Fatalf("add backend: %v", err)
	}
	mBackend := r1.Added[0]
	if mBackend.Agent != "claude" || mBackend.Role != "Backend Engineer" || len(mBackend.ClaimIDs) != 1 {
		t.Fatalf("unexpected backend member: %+v", mBackend)
	}
	if _, err := os.Stat(mBackend.BriefFile); err != nil {
		t.Fatalf("brief file missing: %v", err)
	}
	// Verify path claim is active.
	if claims := d.claimList(repo); len(claims) != 1 {
		t.Fatalf("expected 1 active path claim, got %+v", claims)
	}

	// Sharded add with --tasks in worktree mode.
	r2, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm:     sw.ID,
		Name:      "ui",
		Role:      "Frontend Engineer",
		Agent:     "codex",
		Workspace: "worktree",
		Tasks:     []string{"Header", "Sidebar"},
		Brief:     "Shared style rules",
		Command:   []string{"cat"},
	})
	if err != nil {
		t.Fatalf("add sharded worktree workers: %v", err)
	}
	if len(r2.Added) != 2 || r2.Added[0].Name != "ui-1" || r2.Added[1].Name != "ui-2" {
		t.Fatalf("unexpected sharded members: %+v", r2.Added)
	}
	for _, m := range r2.Added {
		if m.Workspace != proto.SwarmWorkspaceWorktree || m.Worktree == "" || m.Branch == "" {
			t.Fatalf("expected worktree metadata for %s, got %+v", m.Name, m)
		}
		if _, err := os.Stat(m.Worktree); err != nil {
			t.Fatalf("worktree dir missing for %s: %v", m.Name, err)
		}
	}

	// Verify environment injection for spawned worker pane.
	env := d.environment(ses.ID, mBackend.PaneID, "/bin/sh", []string{
		"HYLA_SWARM=" + sw.ID,
		"HYLA_SWARM_MEMBER=backend",
		"HYLA_SWARM_ROLE=Backend Engineer",
	})
	joinedEnv := strings.Join(env, "\n")
	for _, want := range []string{"HYLA_SWARM=" + sw.ID, "HYLA_SWARM_MEMBER=backend", "HYLA_SWARM_ROLE=Backend Engineer"} {
		if !strings.Contains(joinedEnv, want) {
			t.Fatalf("expected env %q in %s", want, joinedEnv)
		}
	}

	// Kill backend -> releases its path claim.
	k1, err := d.swarmKill(proto.SwarmKillParams{
		Swarm:  sw.ID,
		Target: "backend",
	})
	if err != nil || len(k1.Killed) != 1 || k1.Killed[0] != "backend" {
		t.Fatalf("kill backend: (%+v, %v)", k1, err)
	}
	if claims := d.claimList(repo); len(claims) != 0 {
		t.Fatalf("expected claim released after kill, got %+v", claims)
	}

	// Kill ui-1 with removeWorktree -> cleans up clean worktree.
	_, err = d.swarmKill(proto.SwarmKillParams{
		Swarm:          sw.ID,
		Target:         "ui-1",
		RemoveWorktree: true,
		Force:          true,
	})
	if err != nil {
		t.Fatalf("kill ui-1: %v", err)
	}
	if _, err := os.Stat(r2.Added[0].Worktree); err == nil {
		t.Fatalf("expected worktree %s removed", r2.Added[0].Worktree)
	}

	// Done removes remaining worker panes while keeping coordinator pane alive.
	doneSw, err := d.swarmDone(proto.SwarmDoneParams{
		Swarm:           sw.ID,
		Summary:         "all done",
		RemoveWorktrees: true,
		Force:           true,
	})
	if err != nil || doneSw.Status != proto.SwarmStatusDone {
		t.Fatalf("swarmDone: (%+v, %v)", doneSw, err)
	}
	if _, ok := d.findPaneExists(coordPane); !ok {
		t.Fatal("coordinator pane must remain alive after swarmDone")
	}
}

func TestSwarmBoardMentionsChannelsAndWait(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID

	sw, err := d.swarmInit(proto.SwarmInitParams{Session: ses.ID, Pane: coordPane, Title: "Board Test"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm: sw.ID, Name: "api", Role: "API", Agent: "claude", Channels: []string{"backend"}, Command: []string{"cat"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm: sw.ID, Name: "ui", Role: "UI", Agent: "codex", Channels: []string{"frontend"}, Command: []string{"cat"},
	}); err != nil {
		t.Fatal(err)
	}

	// Channel-scoped message visible to subscriber (api) and coordinator, hidden from ui.
	p1, err := d.swarmPost(proto.SwarmPostParams{
		Swarm: sw.ID, From: "coordinator", Channel: "backend", Body: "Use proto v3",
	})
	if err != nil {
		t.Fatal(err)
	}
	apiBoard, err := d.swarmBoard(proto.SwarmBoardParams{Swarm: sw.ID, Member: "api", UnreadOnly: true, Peek: true})
	if err != nil {
		t.Fatal(err)
	}
	foundBackend := false
	for _, m := range apiBoard.Messages {
		if m.Seq == p1.Message.Seq {
			foundBackend = true
		}
	}
	if !foundBackend {
		t.Fatalf("expected api to see #backend post, got %+v", apiBoard.Messages)
	}
	uiBoard, err := d.swarmBoard(proto.SwarmBoardParams{Swarm: sw.ID, Member: "ui", UnreadOnly: true, Peek: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range uiBoard.Messages {
		if m.Seq == p1.Message.Seq {
			t.Fatalf("ui should not see #backend post without mention: %+v", m)
		}
	}

	// Explicit @ui mention crosses channel boundary and records mention.
	p2, err := d.swarmPost(proto.SwarmPostParams{
		Swarm: sw.ID, From: "api", Channel: "backend", Body: "@ui ready for integration",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(p2.Message.Mentions) != 1 || p2.Message.Mentions[0] != "ui" {
		t.Fatalf("expected mention [ui], got %+v", p2.Message.Mentions)
	}
	uiConsume, err := d.swarmBoard(proto.SwarmBoardParams{Swarm: sw.ID, Member: "ui", UnreadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	foundMention := false
	for _, m := range uiConsume.Messages {
		if m.Seq == p2.Message.Seq {
			foundMention = true
		}
	}
	if !foundMention {
		t.Fatalf("expected ui to see @ui mention across channels, got %+v", uiConsume.Messages)
	}
	// Second unread read for ui is now empty.
	uiEmpty, err := d.swarmBoard(proto.SwarmBoardParams{Swarm: sw.ID, Member: "ui", UnreadOnly: true})
	if err != nil || len(uiEmpty.Messages) != 0 {
		t.Fatalf("expected 0 unread messages after consume, got (%+v, %v)", uiEmpty.Messages, err)
	}

	// Blocking swarmWait wakes immediately when matching mention arrives.
	waitDone := make(chan proto.SwarmWaitResult, 1)
	waitErr := make(chan error, 1)
	go func() {
		res, err := d.swarmWait(nil, proto.SwarmWaitParams{
			Swarm:        sw.ID,
			Member:       "coordinator",
			MentionsOnly: true,
			TimeoutMs:    3000,
		})
		waitDone <- res
		waitErr <- err
	}()
	time.Sleep(60 * time.Millisecond)
	if _, err := d.swarmPost(proto.SwarmPostParams{
		Swarm: sw.ID, From: "api", Body: "@coordinator all tests green",
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-waitDone:
		if err := <-waitErr; err != nil {
			t.Fatalf("swarmWait err: %v", err)
		}
		if res.Reason != "message" || len(res.Messages) != 1 || !strings.Contains(res.Messages[0].Body, "all tests green") {
			t.Fatalf("unexpected wait result: %+v", res)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("swarmWait did not wake on post")
	}

	// Timeout returns TimedOut=true cleanly.
	toRes, err := d.swarmWait(nil, proto.SwarmWaitParams{
		Swarm:        sw.ID,
		Member:       "coordinator",
		MentionsOnly: true,
		TimeoutMs:    80,
	})
	if err != nil || !toRes.TimedOut || toRes.Reason != "timeout" {
		t.Fatalf("expected timeout result, got (%+v, %v)", toRes, err)
	}

	// Lost-wakeup fix: post arriving BEFORE swarmWait returns immediately
	// and advances coordinator's ReadSeq so the next wait does not duplicate it.
	if _, err := d.swarmPost(proto.SwarmPostParams{
		Swarm: sw.ID, From: "ui", Body: "@coordinator finished before wait",
	}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	immRes, err := d.swarmWait(nil, proto.SwarmWaitParams{
		Swarm:        sw.ID,
		Member:       "coordinator",
		MentionsOnly: true,
		TimeoutMs:    2000,
	})
	if err != nil || immRes.Reason != "message" || len(immRes.Messages) != 1 || !strings.Contains(immRes.Messages[0].Body, "finished before wait") {
		t.Fatalf("expected immediate unread mention, got (%+v, %v)", immRes, err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("expected immediate wakeup, took %v", time.Since(start))
	}
	dupRes, err := d.swarmWait(nil, proto.SwarmWaitParams{
		Swarm:        sw.ID,
		Member:       "coordinator",
		MentionsOnly: true,
		TimeoutMs:    80,
	})
	if err != nil || !dupRes.TimedOut {
		t.Fatalf("expected read cursor advanced so next wait times out, got (%+v, %v)", dupRes, err)
	}
}

func TestSwarmWaitWakesWhenWorkersExit(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID

	sw, err := d.swarmInit(proto.SwarmInitParams{Session: ses.ID, Pane: coordPane, Title: "Exit Test"})
	if err != nil {
		t.Fatal(err)
	}
	addRes, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm: sw.ID, Name: "worker", Role: "Worker", Agent: "claude", Command: []string{"cat"},
	})
	if err != nil {
		t.Fatal(err)
	}
	workerPane := addRes.Added[0].PaneID

	waitDone := make(chan proto.SwarmWaitResult, 1)
	go func() {
		res, _ := d.swarmWait(nil, proto.SwarmWaitParams{
			Swarm:        sw.ID,
			MentionsOnly: true,
			TimeoutMs:    3000,
		})
		waitDone <- res
	}()

	time.Sleep(60 * time.Millisecond)
	_ = d.removePane(workerPane)

	select {
	case res := <-waitDone:
		if res.Reason != "workers_exited" || res.TimedOut {
			t.Fatalf("expected workers_exited wakeup, got %+v", res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("swarmWait hung after worker pane exited")
	}
}

func TestSwarmStallDetection(t *testing.T) {
	base := func() *proto.Swarm {
		return &proto.Swarm{
			ID:     "sw_test",
			Status: proto.SwarmStatusActive,
			Members: []proto.SwarmMember{
				{Name: "coordinator", State: string(proto.Idle), ReadSeq: 1},
				{Name: "api", State: string(proto.Idle), LastPostSeq: 0},
			},
			Messages: []proto.SwarmMessage{
				{Seq: 1, From: "coordinator", Mentions: []string{"api"}, Kind: "brief", Body: "@api start"},
			},
		}
	}

	// 1. Not stalled while any member is working.
	working := base()
	working.Members[1].State = string(proto.Working)
	if st := detectSwarmStall(working); st != nil {
		t.Fatalf("expected nil stall while worker working, got %+v", st)
	}

	// 2. Unread coordinator post.
	unread := base()
	unread.Messages = append(unread.Messages, proto.SwarmMessage{Seq: 2, From: "api", Body: "done"})
	if st := detectSwarmStall(unread); st == nil || st.Kind != "unread_coordinator" || st.Target != "coordinator" {
		t.Fatalf("expected unread_coordinator, got %+v", st)
	}

	// 3. Unanswered @mention.
	mention := base()
	if st := detectSwarmStall(mention); st == nil || st.Kind != "unanswered_mention" || st.Target != "api" {
		t.Fatalf("expected unanswered_mention for api, got %+v", st)
	}

	// 4. Exited silent worker.
	exited := base()
	exited.Members[1].State = string(proto.Exited)
	if st := detectSwarmStall(exited); st == nil || st.Kind != "exited_silent" {
		t.Fatalf("expected exited_silent, got %+v", st)
	}

	// 5. All idle with no pending posts.
	idle := base()
	idle.Members[1].LastPostSeq = 2
	idle.Members[0].ReadSeq = 2
	idle.Messages = append(idle.Messages, proto.SwarmMessage{Seq: 2, From: "api", Body: "done"})
	if st := detectSwarmStall(idle); st == nil || st.Kind != "all_idle" {
		t.Fatalf("expected all_idle, got %+v", st)
	}
}

func TestSwarmHelperPermissionsAndOverviewPersistence(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID

	sw, err := d.swarmInit(proto.SwarmInitParams{Session: ses.ID, Pane: coordPane, Title: "Perms"})
	if err != nil {
		t.Fatal(err)
	}
	rA, err := d.swarmAdd(proto.SwarmAddParams{Swarm: sw.ID, Name: "alpha", Role: "Lead", Agent: "claude", Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	rB, err := d.swarmAdd(proto.SwarmAddParams{Swarm: sw.ID, Name: "beta", Role: "Peer", Agent: "codex", Command: []string{"cat"}})
	if err != nil {
		t.Fatal(err)
	}
	// alpha adds its own helper.
	rH, err := d.swarmAdd(proto.SwarmAddParams{
		Swarm: sw.ID, Pane: rA.Added[0].PaneID, Name: "alpha-sub", Role: "Helper", Agent: "claude", Command: []string{"cat"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rH.Added[0].AddedBy != "alpha" {
		t.Fatalf("expected addedBy=alpha, got %q", rH.Added[0].AddedBy)
	}

	// alpha cannot kill coordinator or sibling beta.
	if _, err := d.swarmKill(proto.SwarmKillParams{Swarm: sw.ID, Pane: rA.Added[0].PaneID, Target: "coordinator"}); err == nil {
		t.Fatal("worker must not kill coordinator")
	}
	if _, err := d.swarmKill(proto.SwarmKillParams{Swarm: sw.ID, Pane: rA.Added[0].PaneID, Target: rB.Added[0].Name}); err == nil {
		t.Fatal("worker must not kill sibling")
	}
	// alpha CAN kill its own helper.
	if res, err := d.swarmKill(proto.SwarmKillParams{Swarm: sw.ID, Pane: rA.Added[0].PaneID, Target: "alpha-sub"}); err != nil || len(res.Killed) != 1 {
		t.Fatalf("expected alpha to kill its helper, got (%+v, %v)", res, err)
	}

	// Overview writes markdown and opens a file pane when requested.
	ov, err := d.swarmOverview(proto.SwarmOverviewParams{Swarm: sw.ID, OpenPane: true})
	if err != nil {
		t.Fatalf("swarmOverview: %v", err)
	}
	if ov.PaneID == "" || !strings.Contains(ov.Markdown, "# Swarm: Perms") || !strings.Contains(ov.Markdown, "@alpha") {
		t.Fatalf("unexpected overview: %+v", ov)
	}
	if _, err := os.Stat(filepath.Join(d.swarmDir(sw.ID), "overview.md")); err != nil {
		t.Fatalf("overview file missing: %v", err)
	}

	// Verify persistence across Daemon reload.
	d2 := &Daemon{dir: d.dir}
	d2.loadSwarms()
	if len(d2.swarms) != 1 || d2.swarms[0].ID != sw.ID || len(d2.swarms[0].Members) != 4 {
		t.Fatalf("unexpected reloaded swarms: %+v", d2.swarms)
	}

	// Close via RPC cleans up worker & overview panes while preserving coordinator pane.
	raw, _ := json.Marshal(proto.SwarmCloseParams{Swarm: sw.ID})
	if _, err := d.call(nil, "swarm.close", raw); err != nil {
		t.Fatalf("swarm.close RPC: %v", err)
	}
	if _, ok := d.findPaneExists(coordPane); !ok {
		t.Fatal("coordinator pane must survive swarm.close")
	}
}

func TestSwarmForkCrossAgentFallback(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	ses, err := d.create(proto.CreateParams{Project: "sw", Dir: repo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.removeSession(ses.ID) })
	coordPane := ses.Panes[0].ID
	pn := d.findPane(coordPane)
	pn.mu.Lock()
	pn.info.Agent = "claude"
	pn.mu.Unlock()

	if _, err := d.contextSet(proto.ContextSetParams{
		Session: ses.ID,
		Pane:    coordPane,
		Key:     "decision",
		Content: "Use HS256 for dev tokens",
	}); err != nil {
		t.Fatal(err)
	}

	res, err := d.swarmAdd(proto.SwarmAddParams{
		Session: ses.ID,
		Pane:    coordPane,
		Name:    "reviewer",
		Role:    "Adversarial Reviewer",
		Agent:   "codex",
		Fork:    "coordinator",
		Brief:   "Review the auth diff",
		Command: []string{"cat"},
	})
	if err != nil {
		t.Fatalf("cross-agent fork swarmAdd: %v", err)
	}
	data, err := os.ReadFile(res.Added[0].BriefFile)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{"Forked Context Handoff", "Use HS256 for dev tokens", "Review the auth diff"} {
		if !strings.Contains(content, want) {
			t.Fatalf("expected %q in brief file:\n%s", want, content)
		}
	}
}
