package evolution

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

const sampleCount = 3

func parseBenchmark(text, name, unit string) ([]float64, float64, error) {
	var samples []float64
	for line := range strings.SplitSeq(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		bench, cpu, parallel := strings.Cut(f[0], "-")
		if bench != name {
			continue
		}
		if parallel {
			if _, err := strconv.Atoi(cpu); err != nil {
				continue
			}
		}
		iterations, err := strconv.Atoi(f[1])
		if err != nil || iterations < 1 {
			continue
		}
		for i := 3; i < len(f); i += 2 {
			if f[i] != unit {
				continue
			}
			v, err := strconv.ParseFloat(f[i-1], 64)
			if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, 0, fmt.Errorf("invalid %s sample: %q", unit, f[i-1])
			}
			samples = append(samples, v)
		}
	}
	if len(samples) != sampleCount {
		return nil, 0, fmt.Errorf("expected %d %s samples for %s, got %d; use one top-level benchmark without sub-benchmarks", sampleCount, unit, name, len(samples))
	}
	sorted := slices.Clone(samples)
	slices.Sort(sorted)
	return samples, sorted[sampleCount/2], nil
}

// parseTestOutcomes reads `go test -json` events into each test's final
// outcome: "pass", "fail" or "skip". Subtests are included.
func parseTestOutcomes(out []byte) map[string]string {
	outcomes := map[string]string{}
	for line := range strings.SplitSeq(string(out), "\n") {
		var ev struct {
			Action string
			Test   string
		}
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Test == "" {
			continue
		}
		switch ev.Action {
		case "pass", "fail", "skip":
			outcomes[ev.Test] = ev.Action
		}
	}
	return outcomes
}

// diffOutcomes checks that a candidate runs exactly the tests of the
// baseline with the same outcomes: the same behaviour, test by test.
func diffOutcomes(baseline, candidate map[string]string) error {
	if baseline == nil {
		return nil
	}
	for name, want := range baseline {
		got, ok := candidate[name]
		if !ok {
			return fmt.Errorf("behaviour changed: test %s is missing (was %s)", name, want)
		}
		if got != want {
			return fmt.Errorf("behaviour changed: test %s was %s on baseline, %s now", name, want, got)
		}
	}
	for name, got := range candidate {
		if _, ok := baseline[name]; !ok {
			return fmt.Errorf("behaviour changed: candidate adds test %s (%s)", name, got)
		}
	}
	return nil
}
