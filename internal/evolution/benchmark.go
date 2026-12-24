package evolution

import (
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
