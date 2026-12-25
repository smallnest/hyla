package evolution

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestAgentCost(t *testing.T) {
	if c := agentCost([]byte("{\"result\":\"ok\",\"total_cost_usd\":1.25}\n"), 10); c != 1.25 {
		t.Errorf("claude cost = %v", c)
	}
	if c := agentCost([]byte("done\nTokens used: 2,500,000\n"), 2); c != 5 {
		t.Errorf("tokens cost = %v", c)
	}
	if c := agentCost([]byte("tokens used\n1_000\n"), 0); c != 0 {
		t.Errorf("no price cost = %v", c)
	}
	if c := agentCost([]byte("nothing"), 10); c != 0 {
		t.Errorf("missing cost = %v", c)
	}
}

func writeRepo(t *testing.T, withFuzz bool) (repo, pkg string) {
	t.Helper()
	repo = t.TempDir()
	pkg = filepath.Join(repo, "calc")
	if err := os.Mkdir(pkg, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module fixture\ngo 1.24\n")
	write("calc/calc.go", "package calc\nconst Size = 128\n")
	test := `package calc
import "testing"
var sink []byte
func TestSize(t *testing.T){if Size<16 {t.Error("too small")}}
func BenchmarkCalc(b *testing.B){ for i:=0;i<b.N;i++{sink=make([]byte,Size)} }
`
	if withFuzz {
		test += `func FuzzSize(f *testing.F){ f.Add(uint8(1)); f.Fuzz(func(t *testing.T, n uint8){ if Size < 16 { t.Fatal("too small") } }) }
`
	}
	write("calc/calc_test.go", test)
	git := func(args ...string) {
		t.Helper()
		if _, err := command(t.Context(), repo, nil, append([]string{"git"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	return repo, pkg
}

// writeAgent creates a script that sets Size = next(current Size) and reports a
// Claude-style dollar cost.
func writeAgent(t *testing.T, cost float64, next string) []string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "agent.sh")
	body := `#!/bin/sh
size=$(sed -n 's/.*Size = \([0-9]*\).*/\1/p' calc/calc.go)
printf 'package calc\nconst Size = %d\n' "$((` + next + `))" > calc/calc.go
echo '{"total_cost_usd": ` + strconv.FormatFloat(cost, 'f', -1, 64) + `}'
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return []string{script}
}

func TestEvolutionBudgetAndParallel(t *testing.T) {
	_, pkg := writeRepo(t, false)
	t.Setenv("GOFLAGS", "-benchtime=1x")
	// Two proposers: the second halves Size (better), the first drops it to 96
	// (worse). Each reports $0.6, so a $1 budget allows two rounds.
	c := Config{
		Package: pkg, Bench: "BenchmarkCalc", Goal: "bytes", Duration: 2 * time.Minute,
		Generations: 5, Out: filepath.Join(t.TempDir(), "results"), Budget: 1.0,
		Agent:  writeAgent(t, 0.6, "size-32"),
		Agents: [][]string{writeAgent(t, 0.6, "size-1")},
	}
	r, err := Run(t.Context(), c, nil)
	if err != nil {
		t.Fatalf("%+v: %v", r, err)
	}
	if r.StopReason != "budget" || r.Spent < 1.0 || len(r.Generations) != 2 {
		t.Fatalf("want stop on budget after 1 round: %+v", r)
	}
	if r.Generations[1].Decision != "improved" || r.Generations[1].Proposer != 0 || r.Generations[1].Median != 96 {
		t.Fatalf("expected proposer 0 to win generation 1: %+v", r.Generations[1])
	}
}

func TestEvolutionBinaryGoal(t *testing.T) {
	_, pkg := writeRepo(t, false)
	t.Setenv("GOFLAGS", "-benchtime=1x")
	c := Config{Package: pkg, Bench: "BenchmarkCalc", Goal: "binary", Duration: 2 * time.Minute, Generations: 1,
		Out: filepath.Join(t.TempDir(), "results"), Agent: writeAgent(t, 0, "size/2")}
	r, err := Run(t.Context(), c, nil)
	if err != nil || r.Unit != "bytes" || len(r.Generations) != 2 {
		t.Fatalf("%+v: %v", r, err)
	}
	if r.Generations[0].Median <= 0 {
		t.Fatalf("expected nonzero binary size: %+v", r.Generations[0])
	}
}

func TestEvolutionFuzz(t *testing.T) {
	_, pkg := writeRepo(t, true)
	t.Setenv("GOFLAGS", "-benchtime=1x")
	c := Config{Package: pkg, Bench: "BenchmarkCalc", Goal: "bytes", Duration: 2 * time.Minute, Generations: 1,
		Out: filepath.Join(t.TempDir(), "results"), Agent: writeAgent(t, 0, "size/2"), Fuzz: "FuzzSize", FuzzTime: time.Second}
	r, err := Run(t.Context(), c, nil)
	if err != nil || r.Generations[1].Decision != "improved" {
		t.Fatalf("%+v: %v", r, err)
	}
}

func TestDifferentialOutcomes(t *testing.T) {
	out := []byte(`{"Action":"run","Test":"TestSize"}
{"Action":"pass","Test":"TestSize"}
{"Action":"skip","Test":"TestOther"}
{"Action":"fail","Test":"TestSize/sub"}
{"Action":"pass"}
`)
	got := parseTestOutcomes(out)
	if len(got) != 3 || got["TestSize"] != "pass" || got["TestOther"] != "skip" || got["TestSize/sub"] != "fail" {
		t.Fatalf("outcomes %v", got)
	}
	base := map[string]string{"TestSize": "pass", "TestOther": "skip"}
	if err := diffOutcomes(base, map[string]string{"TestSize": "pass", "TestOther": "skip"}); err != nil {
		t.Fatal(err)
	}
	for name, cand := range map[string]map[string]string{
		"changed": {"TestSize": "skip", "TestOther": "skip"},
		"missing": {"TestSize": "pass"},
		"added":   {"TestSize": "pass", "TestOther": "skip", "TestNew": "pass"},
	} {
		if err := diffOutcomes(base, cand); err == nil {
			t.Errorf("%s: expected a behaviour change error", name)
		}
	}
}
