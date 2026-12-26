package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"

	"hyla/internal/proto"
)

func budgetCommand(run *proto.FactoryRun, prompt string) []string {
	if run.MaxTokens == 0 && run.MaxCostUSD == 0 {
		return dreamCommand(run.Agent, prompt)
	}
	cmd := []string{"claude", "-p", "--verbose", "--output-format", "stream-json"}
	if run.MaxCostUSD > 0 {
		cmd = append(cmd, "--max-budget-usd", strconv.FormatFloat(run.MaxCostUSD, 'f', -1, 64))
	}
	return append(cmd, prompt)
}

type dreamUsage struct {
	Input  int `json:"input_tokens"`
	Output int `json:"output_tokens"`
	Read   int `json:"cache_read_input_tokens"`
	Write  int `json:"cache_creation_input_tokens"`
}

func (u dreamUsage) total() int { return u.Input + u.Output + u.Read + u.Write }

// Claude can emit multiple content blocks for one assistant message. Count
// its latest usage once. A result record carries cumulative totals.
func dreamMeter(data []byte) (int, float64) {
	// The terminal replay stream inserts a reset after each wrapped row.
	data = bytes.ReplaceAll(data, []byte("\x1b[0m"), nil)
	counts := map[string]int{}
	total := 0
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var e struct {
			Type    string
			Usage   dreamUsage
			Cost    float64 `json:"total_cost_usd"`
			Message struct {
				ID    string
				Usage dreamUsage
			}
		}
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		switch e.Type {
		case "assistant":
			id := e.Message.ID
			if id != "" {
				n := max(counts[id], e.Message.Usage.total())
				total += n - counts[id]
				counts[id] = n
			}
		case "result":
			return max(total, e.Usage.total()), e.Cost
		}
	}
	return total, 0
}

func (d *Daemon) checkDreamBudget(run *proto.FactoryRun, idx int, data []byte, finished bool) string {
	tokens, cost := dreamMeter(data)
	d.mu.Lock()
	task := &run.Tasks[idx]
	task.Tokens = max(task.Tokens, tokens)
	task.CostUSD = max(task.CostUSD, cost)
	tokens = task.Tokens
	d.mu.Unlock()
	if run.MaxTokens > 0 && tokens >= run.MaxTokens {
		return fmt.Sprintf("token budget reached (%d)", tokens)
	}
	if run.MaxCostUSD > 0 && cost >= run.MaxCostUSD {
		return fmt.Sprintf("cost budget reached ($%.4f)", cost)
	}
	if finished && run.MaxTokens > 0 && tokens == 0 {
		return "agent supplied no token usage"
	}
	return ""
}
