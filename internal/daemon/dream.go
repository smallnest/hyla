package daemon

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"hyla/internal/proto"
)

func dreamCommand(agent, prompt string) []string {
	switch agent {
	case "claude", "pi", "pigo":
		return []string{agent, "-p", prompt}
	case "codex":
		return []string{agent, "exec", "--sandbox", "workspace-write", prompt}
	case "opencode":
		return []string{agent, "run", prompt}
	}
	return []string{agent, prompt}
}

type checkTail []byte

func (b *checkTail) Write(p []byte) (int, error) {
	const limit = 1500
	n := len(p)
	if n >= limit {
		*b = append((*b)[:0], p[n-limit:]...)
	} else {
		start := max(0, len(*b)+n-limit)
		*b = append((*b)[start:], p...)
	}
	return n, nil
}

func (d *Daemon) saveDream(run proto.FactoryRun) {
	dir := filepath.Join(d.dir, "dreams")
	data, err := json.Marshal(run)
	if err == nil {
		err = os.MkdirAll(dir, 0700)
	}
	if err == nil {
		err = writeAtomic(filepath.Join(dir, run.ID+".json"), data)
	}
	if err != nil {
		d.log.Printf("saving dream %s: %v", run.ID, err)
	}
}

// Only finished runs are archived. Restarting the daemon never starts another agent.
func (d *Daemon) loadDreams() {
	dir := filepath.Join(d.dir, "dreams")
	files, _ := os.ReadDir(dir)
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".json" || !file.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		var run proto.FactoryRun
		if err == nil && json.Unmarshal(data, &run) == nil && run.Dream && run.ID+".json" == file.Name() && (run.Status == "done" || run.Status == "stopped") {
			d.factoryRuns = append(d.factoryRuns, &run)
		}
	}
	slices.SortFunc(d.factoryRuns, func(a, b *proto.FactoryRun) int { return cmp.Compare(a.CreatedAt, b.CreatedAt) })
}
