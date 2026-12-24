package cli

import (
	"errors"
	"testing"
)

func TestEvolveFlags(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--bench", "Benchmark.*"},
		{"--bench", "BenchmarkCalc", "--duration", "0s"},
		{"--bench", "BenchmarkCalc", "--generations", "-1"},
		{"--bench", "BenchmarkCalc", "--goal", "unsupported"},
		{"--bench", "BenchmarkCalc", "--agent", ""},
		{"--bench", "BenchmarkCalc", "--budget", "1"},
		{"--bench", "BenchmarkCalc", ".", "."},
	} {
		if err := evolveCmd(args); !errors.Is(err, errUsage) {
			t.Errorf("evolve %v: %v", args, err)
		}
	}
}
