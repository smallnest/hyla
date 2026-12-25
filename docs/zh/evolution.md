---
title: Code Evolution 代码达尔文进化
description: 运行一个以最快补丁为目标的优化实验：多个 Agent 并行提案、美元预算控制花费，测试、差分检查和 fuzz 目标守住行为不变。
---

# Code Evolution 代码达尔文进化

选一个包和一个 benchmark，告诉 Hyla：「在保证行为一致的前提下，让它尽可能快。预算 10 美元，运行两小时。」Hyla 会跑一个持续进化实验：每一代让几个 Agent 提交候选补丁，测量它们，淘汰性能退化或改变行为的候选，把最好的补丁带进下一代。获胜的补丁永远不会被自动应用。

## 适用场景

- **热点路径优化**：在有 benchmark 和测试套件的函数或包上提升性能。
- **体积预算**：用 `--goal binary` 缩小编译后的包测试二进制体积。
- **稳健性检查**：用 `--fuzz` 对每个候选运行 fuzz 目标，捕捉测试覆盖不到的行为变化。

## 每一代的过程

1. **提案**：每个 Agent（`--agent` 以及 `--agents` 中的每个）都在当前最佳补丁的临时 clone 上工作，只能改动目标包里的非测试 `.go` 文件。所有 Agent 并行提案。
2. **守卫**：如果包测试在 `-race` 下失败、任何 `go test -json` 结果与基线不同（缺失、新增或 pass/fail/skip 变化），或配置的 fuzz 目标失败，候选会被拒绝。
3. **测量**：对一个顶层 benchmark 采样三次取最低中位数；`--goal binary` 时编译包测试二进制并测量其大小。
4. **选择与记录**：最好的候选成为新的最佳。`report.json` 记录每一代的提案者、花费和中位数；`best.patch` 保存获胜补丁。
5. **停止**：达到 `--generations`、`--duration`，或花费达到 `--budget` 时停止。

花费优先取 Claude 输出里的 `total_cost_usd`，否则按 token 数乘以 `--price`（美元/百万 token）估算。

## 优化目标

| 目标 | 指标 |
| --- | --- |
| `latency` | benchmark 的中位数 ns/op |
| `bytes` | benchmark 的中位数 B/op |
| `allocs` | benchmark 的中位数 allocs/op |
| `binary` | 编译出的包测试二进制大小 |

## 使用方法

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

| 参数 | 含义 |
| --- | --- |
| `--bench Name` | 要测量的顶层 benchmark（`--goal binary` 时不用）。 |
| `--goal latency\|bytes\|allocs\|binary` | 要最小化的指标。 |
| `--budget usd`、`--price usd` | 估算花费达到预算时停止；price 把 token 换算成美元。 |
| `--agents 'a;;b'` | 每一代额外的提案者，用 `;;` 分隔，每个可以带参数。 |
| `--generations N`、`--duration d` | 停止条件。 |
| `--fuzz Name`、`--fuzztime d` | 对每个候选运行指定的 `Fuzz*` 目标。 |
| `--agent '…'` | 第一个提案者命令。 |
| `--out dir` | 写入 `report.json` 和 `best.patch` 的目录。 |
| `--json` | 在 stdout 输出机器可读报告。 |

## 示例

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

`agent 1` 是 `--agent` 提案者，`agent 2` 是 `--agents` 中的第一个。每行显示决策（`baseline`、`improved`、`unchanged`）、中位数、本轮胜出的提案者和本轮花费。
