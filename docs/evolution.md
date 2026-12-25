---
title: Code Evolution
description: "Run an optimization experiment that keeps the fastest patch: multiple agents propose in parallel, a dollar budget caps spend, and tests, differential checks and fuzz targets guard behaviour."
---

# Code Evolution

Pick a package and a benchmark, then tell Hyla: "make it as fast as possible while keeping behaviour identical; budget $10, run two hours". Hyla runs a continuous evolution experiment: each generation asks several agents for candidate patches, measures them, drops the ones that regress or change behaviour, and carries the best patch into the next generation. The winning patch is never applied automatically.

## When to use it

- **Hot-path optimization.** Tighten a benchmark on a function or package that has a benchmark and a test suite.
- **Size budgets.** Shrink a compiled package test binary with `--goal binary`.
- **Robustness checks.** Fuzz a target on every candidate with `--fuzz` to catch behaviour changes the tests miss.

## How a generation works

1. **Propose.** Each agent (the `--agent`, plus every agent in `--agents`) works on a temporary clone of the best patch so far and must only touch non-test `.go` files in the target package. All agents propose in parallel.
2. **Guard.** A candidate is rejected if the package tests fail under `-race`, if any `go test -json` outcome differs from the baseline (missing, added or changed pass/fail/skip), or if the configured fuzz target fails.
3. **Measure.** Hyla takes three samples of the top-level benchmark and keeps the lowest median. For `--goal binary`, it compiles the package test binary and measures its size.
4. **Select and record.** The best candidate becomes the new best. `report.json` records each generation's proposer, cost and median; `best.patch` holds the winning patch.
5. **Stop.** The run stops at `--generations`, at `--duration`, or when spent cost reaches `--budget`.

Cost comes from Claude's `total_cost_usd` output when present; otherwise from token counts times `--price` (US dollars per million tokens).

## Goals

| Goal | Metric |
| --- | --- |
| `latency` | Median ns/op of the benchmark |
| `bytes` | Median B/op of the benchmark |
| `allocs` | Median allocs/op of the benchmark |
| `binary` | Size of the compiled package test binary |

## Usage

```sh
hyla evolve ./internal/daemon \
  --bench BenchmarkDispatch \
  --goal latency \
  --budget 10 --price 3 \
  --agents 'claude -p;;codex exec' \
  --generations 5 --duration 2h \
  --fuzz FuzzEncode --fuzztime 10s \
  --out evolve-out
```

| Flag | Meaning |
| --- | --- |
| `--bench Name` | Top-level benchmark to measure (not used with `--goal binary`). |
| `--goal latency\|bytes\|allocs\|binary` | What to minimize. |
| `--budget usd`, `--price usd` | Stop when estimated spend reaches the budget; price converts tokens to dollars. |
| `--agents 'a;;b'` | Extra proposers per generation, separated by `;;`; each may include arguments. |
| `--generations N`, `--duration d` | Stop limits. |
| `--fuzz Name`, `--fuzztime d` | Run a `Fuzz*` target on every candidate. |
| `--agent '…'` | First proposer command. |
| `--out dir` | Where `report.json` and `best.patch` are written. |
| `--json` | Machine-readable report on stdout. |

## Example

```sh
$ hyla evolve ./internal/daemon --bench BenchmarkDispatch --goal latency \
    --budget 5 --price 3 --agents 'codex exec' --generations 4 --out evolve-out
Testing BenchmarkDispatch at HEAD (uncommitted changes excluded)
0  baseline   1250 ns/op
1  improved   986 ns/op  (agent 2)  $0.42
2  improved   751 ns/op  (agent 2)  $0.31
3  unchanged  751 ns/op  (agent 1)  $0.18
4  improved   612 ns/op  (agent 2)  $0.35
Results: evolve-out
Best generation 4 saved as best.patch
Budget: $1.26 / $5.00 (generations)
```

`agent 1` is the `--agent` proposer and `agent 2` the first `--agents` entry. Each line shows the decision (`baseline`, `improved`, `unchanged`), the median, which proposer won the round and the round's cost.
