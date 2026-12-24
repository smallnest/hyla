package evolution

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBenchmarkSamples(t *testing.T) {
	text := `BenchmarkCalc/sub-4    1     123 ns/op
BenchmarkCalc-4    1     1000 ns/op  16 B/op  1 allocs/op
BenchmarkCalc-4    1     2.75 ns/op  16 B/op  1 allocs/op
BenchmarkCalc-4    1     1 ns/op  16 B/op  1 allocs/op
PASS`
	for goal, want := range map[string]float64{"latency": 2.75, "bytes": 16, "allocs": 1} {
		s, median, err := parseBenchmark(text, "BenchmarkCalc", unit(goal))
		if err != nil || len(s) != 3 || median != want {
			t.Errorf("%s %v median %v error %v", goal, s, median, err)
		}
	}
	for _, bad := range []string{"", text + text, strings.Replace(text, "2.75", "NaN", 1)} {
		if _, _, err := parseBenchmark(bad, "BenchmarkCalc", "ns/op"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestEvolutionAgent(t *testing.T) {
	if os.Getenv("HYLA_EVOLUTION_FIXTURE") != "1" {
		return
	}
	prompt := os.Args[len(os.Args)-1]
	if !strings.Contains(prompt, "BenchmarkCalc") {
		t.Fatal(prompt)
	}
	src := "calc/calc.go"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	var size int
	switch {
	case strings.Contains(prompt, "128 B/op"):
		size = 64
	case strings.Contains(prompt, "64 B/op") && strings.Contains(string(data), "64"):
		size = 32
	case strings.Contains(prompt, "32 B/op") && strings.Contains(string(data), "32"):
		if strings.Contains(prompt, "Last experiment: rejected") {
			size = 1
		} else {
			if err := os.WriteFile("calc/calc_test.go", nil, 0600); err != nil {
				t.Fatal(err)
			}
			return
		}
	default:
		t.Fatalf("unexpected parent %s for prompt %s", data, prompt)
	}
	if err := os.WriteFile(src, fmt.Appendf(nil, "package calc\nconst Size = %d\n", size), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestEvolution(t *testing.T) {
	repo := t.TempDir()
	pkg := filepath.Join(repo, "calc")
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
	write("calc/calc_test.go", `package calc
import "testing"
var sink []byte
func TestSize(t *testing.T){if Size<16 {t.Error("too small")}}
func BenchmarkCalc(b *testing.B){ for i:=0;i<b.N;i++{sink=make([]byte,Size)} }
`)
	git := func(args ...string) {
		t.Helper()
		if _, err := command(t.Context(), repo, nil, append([]string{"git"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false", "commit", "-qm", "base")
	write("calc/calc.go", "uncommitted")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HYLA_EVOLUTION_FIXTURE", "1")
	t.Setenv("GOFLAGS", "-benchtime=1x")
	c := Config{Package: pkg, Bench: "BenchmarkCalc", Goal: "bytes", Duration: 2 * time.Minute, Generations: 4, Out: filepath.Join(t.TempDir(), "results"), Agent: []string{exe, "-test.run=^TestEvolutionAgent$", "--"}}
	r, err := Run(t.Context(), c, nil)
	if err != nil || r.Best != 2 || len(r.Generations) != 5 || r.Generations[2].Parent != 1 || r.Generations[2].Median != 32 {
		t.Fatalf("%+v: %v", r, err)
	}
	if !strings.Contains(r.Generations[3].Reason, "calc_test.go") || !strings.Contains(r.Generations[4].Reason, "too small") {
		t.Fatalf("rejections %+v", r.Generations)
	}
	data, err := os.ReadFile(filepath.Join(pkg, "calc.go"))
	if err != nil || string(data) != "uncommitted" {
		t.Fatalf("source changed %q, %v", data, err)
	}
	report, err := os.ReadFile(filepath.Join(c.Out, "report.json"))
	var saved Report
	if err != nil || json.Unmarshal(report, &saved) != nil || saved.Best != r.Best {
		t.Fatalf("bad saved report %s %v", report, err)
	}
	git("apply", "--cached", "--check", filepath.Join(c.Out, "best.patch"))
}
