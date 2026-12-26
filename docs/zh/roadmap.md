---
title: 功能路线图
description: Hyla 接下来可能成为的样子——四个功能设想，以及每一项目前实现到了什么程度。
---

# 功能路线图

[AI 工作台](./agents.md) · 按 Cmd/Ctrl+Shift+I，输入“给我三个搜索方案”，复制推荐的提示词，粘贴给智能体。以下示例对应当前源码。

每项功能都标明了目前的实现状态：

| 标记 | 含义 |
| --- | --- |
| **已实现** | 核心功能可用，可能还差少量打磨。 |
| **部分实现** | 基础已就绪，还缺的部分会逐项列出。 |
| **未开始** | 只是设想。 |

## 总览

| # | 功能 | 状态 | 在哪里 |
| --- | --- | --- | --- |
| 1 | Parallel Universe 平行宇宙编程 | 部分实现 | `hyla arena`、`hyla universe` · [文档](./universe.md) |
| 2 | Dream Mode 做梦模式 | 部分实现 | `hyla dream` · [文档](./dream.md) |
| 3 | Agent Wormhole 跨机器工作迁移 | 部分实现 | `hyla wormhole` · [Agent Wormhole](./wormhole.md) |
| 4 | Hyla Swarm 多智能体协作群 | 已实现 | `hyla swarm` · [文档](./swarm.md) |

## 1. Parallel Universe 平行宇宙编程

**状态：部分实现**

Write once. Explore every possibility.

让程序员同时体验一个产品的多个未来。比如输入：

> 重新设计这个项目的首页，给我三个完全不同的方案。

Hyla 自动启动三个 Agent，各自在独立的 worktree 中实现、编译、启动服务，然后把三个结果并排呈现：

- 在 A 页面点击登录，B、C 同步执行相同操作。
- 三个版本同时滚动、输入、跳转。
- 实时对比性能、内存、测试结果。
- 可以说「我要 A 的导航栏、B 的布局、C 的配色」，让 Agent 合成第四个版本。
- 同样的思路也可以用于后端：向三个实现发送相同的请求，对比响应和性能。

**已实现**

- `hyla arena start`：多个 Agent 在同一 prompt 上、在隔离 worktree 中并行竞速（见 [多智能体竞技场与交叉审查](./arena.md)）。
- `hyla universe start` 是 `hyla arena start` 的别名（见 [平行宇宙编程](./universe.md)）。
- `hyla universe preview <id> [--cmd '…']`：在每个 worktree 里运行前台服务，打开一个页面并排显示各 lane 的实时预览；不传 `--cmd` 时会从 worktree 里读启动命令（`package.json`、`deno.json`、`Makefile`、Django、Cargo、Go，或只有一个 `index.html`），并用 `PORT`/`HOST` 把预留端口交给它。
- 该页面里的「Mirror scroll, clicks, typing and navigation from the first pane」会同步滚动比例、唯一 `button`/`a[href]` 的点击、按 id/name/DOM 路径定位的可同步的表单字段（含焦点），以及各 pane 的跳转（`pushState` 也在内）。
- `hyla universe preview <id> --cmd '…' --pane` 在 Hyla 的 browser pane 中打开预览页（设置了 `HYLA_PANE` 时在当前 pane 旁 split，否则新建会话）；若各 lane 尚无检查结果，会自动执行 arena 的 `--test` 命令，也可用 `--test "<cmd>"` 显式指定。
- 指标面板：每个 lane 显示测试结果、内存（RSS）、延迟、改动行数和提交数，页面每两秒从 `/universe/metrics` 刷新。
- 请求对比：页面把同一个请求（`/universe/request`）发给每个 lane，并排显示状态码、延迟和响应体，并标出响应是否一致。
- `Combine`：页面表单（或 `hyla universe combine <id> "…" [--agent …]`）让 Agent 在分支 `arena/<id>/combine` 上合成第四个版本，并作为新的 Hyla 会话打开。

## 2. Dream Mode 做梦模式

**状态：部分实现**

你睡觉的时候，Hyla 自己寻找值得解决的问题。Factory 需要你提供 Issue，而 Dream Mode 会主动发现任务、在隔离环境中完成，并留下一份晨报。

各梦境的自主探索目标：

| 模式 | 自主探索目标 |
| --- | --- |
| Performance | 寻找性能瓶颈，做基准测试和优化 |
| Quality | 寻找代码缺陷和异常边界 |
| Testing | 补足测试，寻找偶发失败 |
| Architecture | 探索更简单的架构 |
| Feature | 根据项目现状制作新功能原型 |
| Wild | 尝试开发者可能从未想过的创意 |

所有实验都在隔离环境中完成，设置 token、时间、资源预算，默认不合并、不发布。Hyla 的青蛙晚上甚至可以趴在那里睡觉，头顶冒出正在研究的问题。

**已实现**

- `hyla dream start [--at HH:MM] [--max-tokens N] [--max-cost-usd N] [--repo dir] [--agent claude] [--modes quality,testing] [--cmd check] [--max-minutes 45] [--max-parallel 1] [--max-output-kb 4096] [--max-repeat-errors 5] [--max-memory-mb N] [--max-cpu-percent N] [--dry-run] [--json]`
- `hyla dream ls`、`hyla dream report [id]`、`hyla dream stop <id>`。
- 六种模式全部可用；每个 task 在 Factory worktree 中运行，不会自动合并（见 [Dream Mode](./dream.md)、[多智能体护栏、否决并立规与夜间工厂](./factory.md)）。
- 晨报：`hyla dream report [id]` 先输出 `Found: N tasks · N candidates · N clean · N failed` 和每个 task 的一行摘要，再列出每个 task 的详情；`--pane` 把晨报写到文件并在 Hyla file pane 中打开（在当前 pane 旁 split 或新建会话）。
- `Review Dreams`：`hyla dream review [id] [--json] [--pane]` 显示每个 task 的状态、结论、改动文件、行数、提交数、分支，以及 review 和 replay 命令；`--pane` 在 Hyla file pane 中打开评审表。
- 实验回放：`hyla dream replay <run> [task] [--agent …] [--prompt …]` 在新的 worktree 中重跑某个实验，并在旁边 split 出一个显示原实验摘要的 file pane。
- 青蛙睡觉动画：有 dream 在运行时，青蛙闭上眼睛、呼吸并慢慢睡着，头顶的思考气泡显示它正在研究的问题（`petme`、`proto.State.Dream`）。
- 资源上限：`--max-memory-mb N` 与 `--max-cpu-percent N` 会在某个 task 的进程树越过上限时中断它，与分钟数和输出上限一样。

- 运行 `hyla dream start --at 23:00 --max-tokens 80000 --max-cost-usd 2`，在本地时间下一个 23:00 启动一次。等待期间需保持 daemon 运行，用 `hyla dream stop <id>` 取消。每个 Claude 任务各有一份预算。费用上限由 Claude 执行，Hyla 根据消息中报告的输入、输出及缓存 token 检查用量，最后一条消息可能超额。打开「会话 → 梦境评审」查看任务状态、分支和用量，或重放实验。

## 3. Agent Wormhole 跨机器工作迁移

**状态：部分实现**

运行 `hyla wormhole pack ../transfer --from <窗格> --task "继续评审"`，检查生成的私有目录后通过安全渠道传输。其中包含 HEAD 历史、暂存和未暂存的修改、未被忽略的未跟踪文件、所选窗格的时间线回合。省略 `--from` 可跳过时间线。在目标机可信环境运行 `hyla wormhole open ./transfer ./new-project`，可加 `--agent claude` 在新会话中读取上下文继续。源任务保持运行。子模块工作区、登录凭证和运行中的进程不会单独迁移。

**后续设想**

把在一台机器上运行的编程任务，直接拖到另一台机器上继续：

```
 MacBook Pro                Linux Server
┌──────────────┐           ┌──────────────┐
│  Claude Code │ ────────► │  Claude Code │
│  Project     │           │  Project     │
│  Context     │           │  Context     │
│  Changes     │           │  Changes     │
└──────────────┘           └──────────────┘
```

典型场景：笔记本快没电了，把任务迁移到服务器；在 Mac 上写代码，拖到 Windows 上验证；本地资源不足，将编译和测试交给远程机器；从公司回家，在另一台电脑继续同一个任务。第一版可以迁移 Git 状态、未提交改动、任务上下文和可恢复的会话记录，在目标机器重新启动 Agent。

Hyla 已经有 daemon、[Remote](./remote.md)、[Pocket](./pocket.md)、[BeaconTower](./beacontower.md) 和 [Sync](./sync.md)，这个方向和现有能力很契合。

## 4. Hyla Swarm 多智能体协作群

**状态：已实现**

以 Antigravity 的 `/swarm` 斜杠命令机制为基础，Hyla Swarm 将**当前窗格的 coding agent（`$HYLA_PANE`）作为主 Agent（`@coordinator`）**，在相邻窗格中调用多个不同模型和角色的 coding agent（`claude`、`codex`、`agy`、`opencode`、`pi`、`pigo`），通过带序号的 `#seq` 共享消息板协同工作（见 [Hyla Swarm](./swarm.md)）。

**已实现**

- `hyla swarm init [title…] [--goal text] [--role role]` 将当前窗格登记为 `@coordinator`（幂等；首次 `add` 也会自动初始化）。
- 内置独立 `/pane-swarm` skill（`~/.claude/skills/pane-swarm`、`~/.agents/skills/pane-swarm`），通过 `hyla skill setup` 安装并自动同步，可用 `hyla skill show pane-swarm` 查看。
- `hyla swarm add <name> [--role …] [--agent …] [--model …] [--workspace inherit|worktree] [--base ref] [--fork member] [--files a,b] [--channels c1,c2] [--direction …] [--anchor …] [--count N | --tasks a,b] <brief…>` 自动分屏并生成独立 brief，注入 `HYLA_SWARM`/`HYLA_SWARM_MEMBER`/`HYLA_SWARM_ROLE`，在共享工作区自动注册 Path Claim，支持 git worktree 隔离与跨 Agent fork 降级交接。
- 带 `#seq` 序号、`@mention` 与 `#channel` 的消息板：`hyla swarm post`、`hyla swarm send`（仅唤醒空闲非主窗格）、`hyla swarm board [--unread|--mentions|--channel|--peek]` 与阻塞式 `hyla swarm wait [--mentions|--worker|--idle]`。
- Antigravity `swarm_monitor` 风格的停滞检测（`unread_coordinator`、`unanswered_mention`、`exited_silent`、`all_idle`）。
- `hyla swarm overview [--open]` 输出 Markdown 总览并在相邻 file pane 中打开或复用；`SessionStart` 与 `UserPromptSubmit` hook 自动增量注入 swarm 成员与未读消息。
- Helper 权限边界：worker 可启动自己的 helper 并仅可关闭自己启动的 helper；`done` / `close` 会清理 worker 并保留主 Agent 窗格。

- 「会话 → Swarm 消息板」展示活跃协作群、成员状态和最近消息。可刷新或直接发帖。

## 优先级

下表保留原清单对这些设想的主观排序，并补充当前状态；难度按首个可用版本估算。

| # | 特性 | 状态 | 惊艳程度 | 实用价值 | 实现难度 |
| --- | --- | --- | :---: | :---: | :---: |
| 1 | 平行宇宙编程 | 部分实现 | ★★★★★ | ★★★★★ | 中 |
| 2 | 做梦模式 | 部分实现 | ★★★★★ | ★★★★ | 中 |
| 3 | 跨机器工作迁移 | 部分实现 | ★★★★ | ★★★★ | 高 |
| 4 | Hyla Swarm 多智能体协作群 | 已实现 | ★★★★★ | ★★★★★ | 中 |

> # Hyla 4.0 — Explore the possibilities.
>
> 白天，你和 AI 一起探索软件的不同未来。
> 夜晚，AI 继续寻找让软件变得更好的可能。

[Hyla 技能](./agents.md)覆盖四项工作流，每项也有独立技能，`/universe`、`/dream`、`/wormhole`、`/pane-swarm` 均可单独调用。运行 `hyla skill show hyla` 可查看当前安装版本的指南。

### 下一步方向

后续工作包括空闲检测、自定义构建步骤的自动执行和主机间直传。
