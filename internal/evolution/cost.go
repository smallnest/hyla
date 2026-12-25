package evolution

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

var tokenLine = regexp.MustCompile(`(?i)tokens? used[:\s]+([0-9][0-9,._]*)`)

// agentCost estimates the dollar cost of an agent run from its output.
// Claude's JSON output reports total_cost_usd; Codex reports token counts
// only, which price (USD per million tokens) turns into dollars.
func agentCost(out []byte, price float64) float64 {
	if cost, ok := claudeCost(out); ok {
		return cost
	}
	if tokens, ok := tokenCount(out); ok {
		return tokens * price / 1e6
	}
	return 0
}

// claudeCost finds total_cost_usd in the last JSON object printed by claude -p.
func claudeCost(out []byte) (float64, bool) {
	var cost float64
	var found bool
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var v struct {
			TotalCostUSD *float64 `json:"total_cost_usd"`
			CostUSD      *float64 `json:"cost_usd"`
		}
		if json.Unmarshal([]byte(line), &v) != nil {
			continue
		}
		switch {
		case v.TotalCostUSD != nil:
			cost, found = *v.TotalCostUSD, true
		case v.CostUSD != nil:
			cost, found = *v.CostUSD, true
		}
	}
	return cost, found
}

// tokenCount reads the "tokens used" line Codex prints at the end of a run.
func tokenCount(out []byte) (float64, bool) {
	var last float64
	var found bool
	for _, m := range tokenLine.FindAllStringSubmatch(string(out), -1) {
		s := strings.NewReplacer(",", "", "_", "").Replace(m[1])
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || v < 0 {
			continue
		}
		last, found = v, true
	}
	return last, found
}
