package daemon

import (
	"encoding/json"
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
