---
title: Git for AI · AI 工作过程的 Git
description: 把每一轮 Agent 的 checkpoint 变成可操作的 AI 工作历史：cherry-pick 某一轮、rebase 一段区间、bisect 定位第一个坏轮次、replay 换 Agent 重试，以及把一行代码 blame 回它的用户指令。
---

# Git for AI · AI 工作过程的 Git

Checkpoint 会在每一轮 Agent 开始前，把当前工作树记录成一个 git tree 快照。Git for AI 把这些快照当作可以操作的历史：

- **Fork**——从任意历史节点在新的 worktree 中继续。
- **Cherry-pick**——把某一轮的改动拿到另一个工作树。
- **Rebase**——在新的 base 上、新的 worktree 中重放一段回合。
- **Bisect**——找出检查命令开始失败的那一轮。
- **Replay**——从 checkpoint 的树出发，换一个 Agent 重试原来的指令。
- **Blame**——找出产生某一行代码的轮次、会话和用户指令。

传统 Git 记录了代码如何变化，这里还能记录为什么这样变化。

## 适用场景

- **实验改坏了**：`bisect --cmd "go test ./..."` 告诉你哪一轮弄坏了构建。
- **某一轮改动想搬走**：`cherry-pick` 把某一轮的 diff 应用到当前分支或某个 pane 的工作树。
- **换模型再试一次**：`replay` 还原来轮次的工作树，并用新 Agent 重新执行原始指令。
- **读懂遗留代码**：`blame` 显示创建这一行的用户指令和会话。

## 使用方法

```sh
hyla checkpoint ls                               # 列出快照，最新的在前
hyla checkpoint create --label "重构前"           # 手动创建快照
hyla checkpoint restore <id>                     # 还原工作树（会自动保存安全备份）
hyla checkpoint fork <id> --branch exp/alt       # 从快照打开 worktree 会话

hyla checkpoint cherry-pick <id> [--target pane|dir]
hyla checkpoint rebase <to-id> [--from <id>] [--base rev] [--branch name]
hyla checkpoint bisect [--from <id>] [--to <id>] --cmd 'go test ./...' [--timeout 5m]
hyla checkpoint replay <id> [--agent codex] [--prompt "…"] [--branch name]
hyla checkpoint blame internal/daemon/factory.go:154 [--line 154] [--target pane|dir]
```

## 各命令的工作方式

- **cherry-pick**：计算某个 checkpoint 相对其上一个 checkpoint（或空树）的 diff，先把目标工作树快照保存为安全备份，再应用这个 diff。`--target` 默认是当前目录，也接受 pane id。
- **rebase**：取 `--from`（默认 `<to>` 之前的一个 checkpoint）到 `<to>` 的 diff，在新的 worktree 会话里把它应用到 `--base`（默认 `HEAD`）。原分支不受影响。
- **bisect**：把每个 checkpoint 的树检出到临时目录，带 `--timeout` 运行 `--cmd`。如果最新的一轮通过，则全部通过；如果最旧的一轮就失败，则第一个 checkpoint 就是坏的；否则二分查找第一个坏的 checkpoint 和最后一个好的 checkpoint。
- **replay**：把 checkpoint 的树恢复到新的 worktree，并在那里启动 Agent。默认 prompt 取该 checkpoint 对应时间线回合中的用户指令。
- **blame**：读取当前文件的这一行，在一串连续相同的 checkpoint 中找到这一行文本最早出现的那个，并报告 checkpoint ID 与决策标签、会话、pane、Agent，以及时间线上最近的用户指令。

## 示例

```sh
$ hyla checkpoint bisect --cmd "go test ./..." --timeout 5m
cp_4f2a  good  exit 0
cp_8b1c  bad  exit 1
cp_6d90  good  exit 0
cp_7e1f  bad  exit 1
first bad: cp_7e1f (add cache layer); last good: cp_6d90

$ hyla checkpoint rebase cp_7e1f --from cp_6d90 --base main --branch rebase-cache
replayed cp_6d90..cp_7e1f on /path/to/worktree as session wf3c9d1 on branch rebase-cache (2 files)

$ hyla checkpoint blame internal/daemon/factory.go:154
internal/daemon/factory.go:154  Status: "queued",
checkpoint: cp_4f2a  auto checkpoint after turn
session:    wf1a2b3  pane 9d8e7f  agent claude (sess_9c1)
instruction: add a queue status to factory tasks
```

## 说明

- 自动 checkpoint 在会话从空闲进入工作中时、本轮编辑开始之前记录。手动快照使用 `checkpoint create`。
- restore 和 cherry-pick 都会留下安全备份 checkpoint，可用 `checkpoint restore <backup>` 撤销。
- checkpoint 按 git 仓库根目录归属；`blame` 和 `bisect` 只查看同一个仓库的 checkpoint。
