package daemon

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// processTreeUsage sums the resident megabytes and the CPU percentage of pid
// and every process under it, which is one agent and the programs it started.
// It reads the machine's process table once, so the two numbers agree.
func processTreeUsage(pid int) (rssMB, cpuPercent float64, err error) {
	if pid <= 0 {
		return 0, 0, errors.New("missing task PID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-Ao", "pid=,ppid=,rss=,pcpu=")
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, err
	}
	children := map[int][]int{}
	rss := map[int]float64{}
	cpu := map[int]float64{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		p, err1 := strconv.Atoi(fields[0])
		parent, err2 := strconv.Atoi(fields[1])
		r, err3 := strconv.ParseFloat(fields[2], 64)
		c, err4 := strconv.ParseFloat(fields[3], 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}
		children[parent] = append(children[parent], p)
		rss[p], cpu[p] = r/1024, c
	}
	if _, ok := rss[pid]; !ok {
		return 0, 0, errors.New("task PID missing from ps output")
	}
	seen := map[int]bool{}
	var walk func(int)
	walk = func(p int) {
		if seen[p] {
			return
		}
		seen[p] = true
		rssMB += rss[p]
		cpuPercent += cpu[p]
		for _, child := range children[p] {
			walk(child)
		}
	}
	walk(pid)
	return rssMB, cpuPercent, nil
}

// usageOf reads a process tree's usage with the daemon's reader, or the
// machine's processes when none was set.
func (d *Daemon) usageOf(pid int) (rssMB, cpuPercent float64, err error) {
	if d.processUsage != nil {
		return d.processUsage(pid)
	}
	return processTreeUsage(pid)
}
