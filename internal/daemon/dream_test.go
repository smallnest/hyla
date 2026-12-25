package daemon

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"hyla/internal/proto"
)

func TestDreamExitAndArchive(t *testing.T) {
	if !marksExit(userShell()) {
		t.Skip("shell does not report command exit")
	}
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	for _, agent := range []string{"false", "true"} {
		raw, _ := json.Marshal(proto.FactoryStartParams{Repo: repo, Agent: agent, Tasks: []string{"Hyla Dream / testing\nInspect"}, CheckCmd: "true", AutoEnqueue: true})
		result, err, handled := d.callOrchestration(nil, "dream.start", raw)
		if err != nil || !handled {
			t.Fatalf("dream.start: %v, %v", handled, err)
		}
		run := result.(proto.FactoryRun)
		if !run.Dream || run.AutoEnqueue || run.Tasks[0].Title != "Hyla Dream / testing" {
			t.Fatal(run)
		}
		archived := &Daemon{dir: d.dir}
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			archived.factoryRuns = nil
			archived.loadDreams()
			if _, err = archived.factoryStatus(run.ID); err == nil {
				break
			}
		}
		got, err := archived.factoryStatus(run.ID)
		if err != nil {
			t.Fatal(err)
		}
		task := got.Tasks[0]
		t.Cleanup(func() { _ = d.closeSession(proto.CloseParams{ID: task.SessionID, RemoveWorktree: true, Force: true}) })
		if task.LaneID != "" || task.Worktree == "" || task.Status != "verified" && agent == "true" || agent == "false" && (task.Status != "failed" || !strings.Contains(task.Error, "status 1")) {
			t.Fatal(task)
		}
	}
}

func TestDreamCommand(t *testing.T) {
	for _, agent := range []string{"codex", "claude", "opencode", "pi", "pigo", "MyWrapper"} {
		cmd := dreamCommand(agent, "one prompt")
		if cmd[0] != agent || cmd[len(cmd)-1] != "one prompt" || (len(cmd) == 2) != (agent == "MyWrapper") {
			t.Fatal(cmd)
		}
	}
}

func TestDreamReplayAndState(t *testing.T) {
	d := testDaemon(t)
	repo := initTestGitRepo(t)
	running := &proto.FactoryRun{
		Dream: true, ID: "fac_running", Repo: repo, Base: "main", Agent: "true", Status: "running",
		Tasks: []proto.FactoryTask{
			{ID: "ft_1", Title: "Hyla Dream / quality", Prompt: "Hyla Dream / quality\nFind a defect.", Branch: "factory/r-1", Status: "running"},
			{ID: "ft_2", Title: "Hyla Dream / testing", Prompt: "Hyla Dream / testing\nInspect tests.", Branch: "factory/r-2", Status: "queued"},
		},
	}
	finished := &proto.FactoryRun{
		Dream: true, ID: "fac_done", Repo: repo, Base: "main", Agent: "true", Status: "done",
		Tasks: []proto.FactoryTask{
			{ID: "ft_old", Title: "Hyla Dream / testing", Prompt: "Inspect tests.", Branch: "factory/x-task-1", Status: "verified", SessionID: "s-old"},
		},
	}
	d.mu.Lock()
	d.factoryRuns = append(d.factoryRuns, finished, running)
	d.mu.Unlock()
	st := d.state()
	if st.Dream == nil || st.Dream.RunID != "fac_running" || st.Dream.Question != "Hyla Dream / quality" || st.Dream.Tasks != 2 || st.Dream.Done != 0 {
		t.Fatalf("dream state = %+v", st.Dream)
	}
	d.mu.Lock()
	running.Tasks[0].Status = "verified"
	d.mu.Unlock()
	if st := d.state(); st.Dream == nil || st.Dream.Question != "Hyla Dream / testing" || st.Dream.Done != 1 {
		t.Fatalf("dream state after one task = %+v", st.Dream)
	}
	// After the run stops there is no dream state to show.
	d.mu.Lock()
	running.Status = "stopped"
	d.mu.Unlock()
	if st := d.state(); st.Dream != nil {
		t.Fatalf("dream state after stop = %+v", st.Dream)
	}
	res, err := d.dreamReplay(proto.DreamReplayParams{Run: "fac_done", Task: "ft_old", Agent: "true"})
	if err != nil {
		t.Fatalf("dreamReplay: %v", err)
	}
	t.Cleanup(func() {
		_ = d.closeSession(proto.CloseParams{ID: res.Session.ID, RemoveWorktree: true, Force: true})
	})
	if res.Branch == "" || res.Worktree == "" || res.PaneID == "" || res.Agent != "true" || !strings.Contains(res.Prompt, "Inspect tests") {
		t.Fatalf("replay result: %+v", res)
	}
	if res.BriefPane == "" || res.BriefPath == "" || len(res.Session.Panes) != 2 {
		t.Fatalf("expected original brief file pane beside the replay: %+v", res)
	}
	brief, err := os.ReadFile(res.BriefPath)
	if err != nil || !strings.Contains(string(brief), "Dream experiment: Hyla Dream / testing") || !strings.Contains(string(brief), "Inspect tests.") {
		t.Fatalf("brief = %q, %v", brief, err)
	}
	if _, err := d.dreamReplay(proto.DreamReplayParams{Run: "fac_done", Task: "9"}); err == nil {
		t.Fatal("expected error for unknown task")
	}
	if _, err := d.dreamReplay(proto.DreamReplayParams{Run: "fac_missing"}); err == nil {
		t.Fatal("expected error for unknown run")
	}
}
