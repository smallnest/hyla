---
title: Dream Mode 做梦模式
description: 让 Hyla 在你睡觉时自己在隔离 worktree 中发现、尝试并验证改进；早上读取晨报、逐项审查每个实验，并把某个实验连同原始记录一起回放。
---

# Dream Mode 做梦模式

运行 `hyla dream start --at 23:00 --max-tokens 80000 --max-cost-usd 2`，在本地时间下一个 23:00 启动一次。等待期间需保持 daemon 运行，用 `hyla dream stop <id>` 取消。每个 Claude 任务各有一份预算。费用上限由 Claude 执行，Hyla 根据消息中报告的输入、输出及缓存 token 检查用量，最后一条消息可能超额。打开「会话 → 梦境评审」查看任务状态、分支和用量，或重放实验。

你睡觉的时候，Hyla 自己寻找值得解决的问题。Factory 需要你提供 Issue，Dream Mode 则从项目中主动挑选任务，在隔离的 worktree 中完成，并留下一份晨报。默认既不合并也不发布任何东西。

## 适用场景

- **夜间改进**：下班前启动一个 dream，早上读取报告。
- **测试与质量体检**：补齐缺失测试、追查偶发失败、寻找边界缺陷。
- **安全的探索**：每个任务都有自己的 worktree 和分支，保留什么由你决定。

## 模式

| 模式 | 目标 |
| --- | --- |
| `performance` | 寻找瓶颈，做基准测试并优化 |
| `quality` | 寻找缺陷和边界情况 |
| `testing` | 补齐缺失测试，追查偶发失败 |
| `architecture` | 探索更简单的设计 |
| `feature` | 基于项目当前状态制作新功能原型 |
| `wild` | 尝试没人想到过的创意 |

## 工作原理

每个任务在 Factory worktree 中运行一个 Agent，并受每个任务的上限约束：分钟数、输出大小和重复错误次数，以及可选的 `--max-memory-mb` 与 `--max-cpu-percent`（进程树越过上限即中断该任务）。可选的 `--cmd` 检查用来验证结果。每个任务最终得到三种结论之一：

- **candidate**：Agent 改了文件（如果设置了检查命令，检查也通过）。
- **clean**：不需要改任何东西。
- **failed**：Agent 失败或检查失败。

dream 运行期间，Hyla 边缘的青蛙会睡着：闭上眼睛、缓缓呼吸，头顶的思考气泡显示它正在研究的问题。

## 晨报与 Review Dreams

```sh
hyla dream report [run-id]        # 默认显示最近一次运行
hyla dream report --pane          # 在 Hyla file pane 中打开晨报
hyla dream review [run-id]        # Review Dreams：每个任务的结论与改动文件
hyla dream review --pane          # 同上，在 file pane 中打开
hyla dream review --json          # 机器可读输出
```

晨报以一行摘要开头：

```text
Found: 6 tasks · 2 candidates · 3 clean · 1 failed
```

每个 candidate 会列出改动文件、增删行数和提交数。`review` 还会给出查看 diff 和回放任务的完整命令。`--pane` 会把报告写到 `<用户缓存>/hyla/dreams/` 并以 file pane 打开；设置了 `HYLA_PANE` 时在当前 pane 旁 split，否则新建会话。

## 回放实验

```sh
hyla dream replay <run-id> [task|index] [--agent name] [--prompt text] [--focus]
```

回放会在新的 worktree 中用你选择的 Agent 重跑一个 dream 任务（默认沿用原来的 Agent 和 prompt），并打开一个摘要 file pane 显示原实验的记录：任务、状态、错误、改动文件和 prompt。可以用它换一个模型重试失败的任务。

## 示例

```sh
hyla dream start --modes quality,testing --cmd "go test ./..." --max-minutes 45
hyla dream start --modes performance --max-memory-mb 2048 --max-cpu-percent 300
hyla dream ls
hyla dream report --pane
hyla dream review
hyla dream replay <run-id> 2 --agent codex --focus
```

资源限制依赖兼容的 `ps`。RSS 一次超限、CPU 连续四次超限或采样失败都会中断任务。采样间隔内的短暂峰值可能不会被检测到。

Review 表格大致如下：

```text
Review Dreams · fac_1a2b · done
#  TASK                                  STATUS        VERDICT    FILES  +LINES  -LINES  COMMITS  BRANCH
1  add missing edge-case tests           check passed  candidate  2      +48     -3      1        dream/1
2  fix flaky TestSyncOrder               check passed  clean      0      +0      -0      0        dream/2
```

随后 `review` 会为每个 candidate 输出改动文件、review 与 replay 命令。
