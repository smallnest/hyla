---
title: 功能路线图
description: Hyla 接下来可能成为的样子——十个功能设想，以及每一项目前实现到了什么程度。
---

# 功能路线图

Hyla 已经有多 Agent 协作的基础设施：Arena、Worktree、Browser、Replay、Merge Queue、Factory、跨模型 Review、Pocket、飞书机器人…… 下面十个设想探索下一步——重新定义程序员和 AI 协作的方式。

每项功能都标明了目前的实现状态：

| 标记 | 含义 |
| --- | --- |
| **已实现** | 核心功能可用，可能还差少量打磨。 |
| **部分实现** | 基础已就绪，还缺的部分会逐项列出。 |
| **未开始** | 只是设想。 |

## 总览

| # | 功能 | 状态 | 在哪里 |
| --- | --- | --- | --- |
| 1 | Parallel Universe 平行宇宙编程 | 已实现 | `hyla arena`、`hyla universe` |
| 2 | Dream Mode 做梦模式 | 已实现 | `hyla dream` |
| 3 | Speculative Execution 推测式编程 | 未开始 | — |
| 4 | Git for AI · AI 工作过程的 Git | 已实现 | `hyla checkpoint`、`hyla handoff`、`hyla review` |
| 5 | Agent Stock Market · Agent 能力交易所 | 未开始 | — |
| 6 | Agent Civilization · Agent 自组织团队 | 未开始 | — |
| 7 | Living Software 会自我修复的软件 | 未开始 | — |
| 8 | Show Me 指给 AI 看 | 未开始 | — |
| 9 | Agent Wormhole 跨机器工作迁移 | 未开始 | — |
| 10 | Code Evolution 代码达尔文进化 | 已实现 | `hyla evolve` |

## 1. Parallel Universe 平行宇宙编程

**状态：已实现**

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
- `hyla universe start` 是 `hyla arena start` 的别名。
- `hyla universe preview <id> --cmd '…'`：在每个 worktree 里运行前台服务，打开一个页面并排显示各 lane 的实时预览。
- 该页面里的「Mirror scroll, clicks and marked searches from the first pane」是动作同步的第一版。
- `hyla universe preview <id> --pane` 在 Hyla 的 browser pane 中打开预览页（设置了 `HYLA_PANE` 时在当前 pane 旁 split，否则新建会话），`--test` 在打开页面之前先跑 arena 的检查命令。
- 指标面板：每个 lane 显示测试结果、内存（RSS）、延迟、改动行数和提交数，页面每两秒从 `/universe/metrics` 刷新。
- 请求对比：页面把同一个请求（`/universe/request`）发给每个 lane，并排显示状态码、延迟和响应体，并标出响应是否一致。
- `Combine`：页面表单（或 `hyla universe combine <id> --request "…" [--agent …]`）让 Agent 在分支 `arena/<id>/combine` 上合成第四个版本，并作为新的 Hyla 会话打开。

## 2. Dream Mode 做梦模式

**状态：已实现**

你睡觉的时候，Hyla 自己寻找值得解决的问题。Factory 需要你提供 Issue，而 Dream Mode 会主动发现任务、在隔离环境中完成，并留下一份晨报。

各梦境的自主动探索目标：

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

- `hyla dream start [--repo dir] [--agent claude] [--modes quality,testing] [--cmd check] [--max-minutes 45] [--max-parallel 1] [--max-output-kb 4096] [--max-repeat-errors 5] [--dry-run] [--json]`
- `hyla dream ls`、`hyla dream report [id]`、`hyla dream stop <id>`。
- 六种模式全部可用；每个 task 在 Factory worktree 中运行，不会自动合并（见 [多智能体护栏、时间旅行与夜间工厂](./factory.md)）。
- 晨报：`hyla dream report [id]` 先输出 `Found: N tasks · N candidates · N clean · N failed` 和每个 task 的一行摘要，再列出每个 task 的详情；`--pane` 把晨报写到文件并在 Hyla file pane 中打开（在当前 pane 旁 split 或新建会话）。
- `Review Dreams`：`hyla dream review [id] [--json] [--pane]` 显示每个 task 的状态、结论、改动文件、行数、提交数、分支，以及 review 和 replay 命令；`--pane` 在 Hyla file pane 中打开。
- 实验回放：`hyla dream replay <run> [task] [--agent …] [--prompt …]` 在新的 worktree 中重跑某个实验，并在旁边 split 出一个显示原实验摘要的 file pane。
- 青蛙睡觉动画：有 dream 在运行时，青蛙闭上眼睛、呼吸并慢慢睡着，头顶的思考气泡显示它正在研究的问题（`petme`、`proto.State.Dream`）。

## 3. Speculative Execution 推测式编程

**状态：未开始**

灵感来自 CPU 的分支预测和推测执行。当 Agent 遇到需要人类决策的问题时，同时探索多个答案。例如 Agent 问「缓存应该使用 Redis 还是本地内存？」而你暂时没有回答，Hyla 就同时分叉出 Redis、本地内存、混合方案三条分支；你回来时面对的是几个带实验结果的方案，只需做选择。

- Agent 可以预测你接下来可能要求的功能，在后台低优先级实现候选方案。
- 你确认方向后，直接接管对应分支。
- 设置最大分叉深度和花费上限。
- 遇到权限、付款、部署等需要明确授权的操作仍然等待。

Your decisions can wait. Your agents don't have to.

## 4. Git for AI · AI 工作过程的 Git

**状态：已实现**

把 Hyla 已有的 Checkpoint 发展成完整的 AI 工作历史：每一次 AI 编程过程组织成一棵可以操作的树。

```
● 开始实现用户认证
│
├── ● Claude 实现 JWT
│   ├── ● 增加刷新机制
│   │   └── ● 测试失败
│   └── ● 改用短期 Token
│       └── ● 测试通过
│
└── ● Codex 实现 Session
    ├── ● Redis 存储
    └── ● SQLite 存储
        └── ★ 当前版本
```

支持：

- **Fork**——从任意历史节点继续工作。
- **Cherry-pick**——挑选某一轮 Agent 产生的改动。
- **Rebase**——将一段任务迁移到新的代码基础上重新执行。
- **Bisect**——自动定位哪一轮 Agent 引入了 Bug。
- **Replay**——换一个模型重新尝试历史任务。
- **Blame**——点击某一行代码，查看产生它的用户指令、Agent 会话和相关决策。

传统 Git 记录了代码如何变化。这里还能记录代码为什么这样变化。

**已实现**

- `hyla checkpoint ls|create|restore|fork`：按轮次保存工作树快照——restore 还原工作树，fork 从快照打开一个隔离 worktree 的会话（见 [多智能体护栏、时间旅行与夜间工厂](./factory.md)）。
- `hyla handoff`：把一个 pane 的近期时间线回合、git 改动和共享上下文板传给另一个 Agent 或 pane（见 [窗格间协同交互](./pane-collaboration.md)）。
- `hyla review`：在 pane 旁 split 出一个只读的对抗交叉审查。
- `hyla checkpoint cherry-pick <id> [--target pane|dir]`：先做一次手动安全快照，再把某一轮 Agent 的改动应用到目标工作树。
- `hyla checkpoint rebase <id> [--from <id>] [--base ref] [--branch name]`：在新的 base 上、新的 worktree 会话里重放一段回合。
- `hyla checkpoint bisect [--from <id>] [--to <id>] --cmd '…'`：对每个 checkpoint 的树运行检查命令，二分找出第一个坏的回合和最后一个好的回合。
- `hyla checkpoint replay <id> [--agent …] [--prompt …] [--branch …]`：把 checkpoint 的树恢复到新 worktree，并在那里启动 Agent（默认 prompt 取原标题记录中对应的用户指令）。
- `hyla checkpoint blame <file>:<line> [--target pane|dir]`：找出引入这一行的回合，以及它的会话、pane、Agent、决策标签和用户指令。

## 5. Agent Stock Market · Agent 能力交易所

**状态：未开始**

根据真实历史任务建立能力画像，让 Hyla 逐渐学会你的项目里什么任务应该交给哪个模型。

| 任务类型 | Claude | Codex | OpenCode | Pigo |
| --- | ---: | ---: | ---: | ---: |
| Go 并发问题 | 89% | 96% | 78% | 85% |
| 前端设计 | 94% | 82% | 85% | 76% |
| 重构 | 91% | 95% | 80% | 87% |
| 文档 | 97% | 88% | 91% | 85% |
| 平均成本 | $2.31 | $1.87 | $0.63 | $0.42 |

然后只需输入 `hyla solve "修复 daemon 偶发的死锁"`，Hyla 根据任务特征、历史成功率、当前额度、成本、耗时自动选择 Agent。策略可选：最快完成、最低成本、最高成功率、综合最优、不计成本。评价依据包括测试结果、用户采纳、后续返工和回滚情况，同时区分任务难度与样本数量。使用得越久，Hyla 越了解你的项目。

## 6. Agent Civilization · Agent 自组织团队

**状态：未开始**

让多个 Agent 像真正的开发团队一样协作。你只说一句「给这个项目增加一个插件系统」，Hyla 创建一个临时团队：Tech Lead、Architect、Developer、Tester 和 Reviewer，共享一块 Board。

- Agent 之间可以主动发起技术讨论，请求另一个 Agent 提供接口。
- 协商修改范围和接口契约，发现依赖后调整任务顺序。
- 对有分歧的方案发起实验，真正需要人类判断的问题提交给你。
- 整个过程可以像看即时战略游戏一样，实时呈现各个 Agent 的状态、依赖和工作成果。
- 有一个 Agent 会议室，你随时进去旁听、插话、做决定。

## 7. Living Software 会自我修复的软件

**状态：未开始**

让 Hyla 连接开发环境、测试环境与经过授权的运行日志。

```
线上出现异常
     ↓
Hyla 获取脱敏后的异常信息
     ↓
创建隔离的复现环境
     ↓
编写能够复现问题的失败测试
     ↓
多个 Agent 尝试修复
     ↓
验证修复与回归测试
     ↓
生成候选补丁
     ↓
手机通知你审核
```

手机上收到：

> 🐸 Hyla 发现了一个昨天引入的问题。已定位到 commit a71c3f2，生成了稳定复现测试，完成修复，全部 328 个测试通过。
>
> [查看复现] [查看补丁] [创建 PR]

整个过程有完整的证据链，生产环境保持只读，发布仍由人授权。

## 8. Show Me 指给 AI 看

**状态：未开始**

用户按下快捷键，在屏幕上直接圈选一个区域，然后说要求：

```
┌──────────────────────────────────────┐
│      ┌───────────────────────┐       │
│      │   这个按钮太丑了       │ ←─── 手绘圈选
│      └───────────────────────┘       │
│                                      │
│    🎙 改成圆角，往左移一点，          │
│       鼠标经过的时候增加阴影。         │
└──────────────────────────────────────┘
```

Hyla 捕获选中区域及相关界面信息，在支持的应用中定位 DOM、组件或源码，把截图、标注和要求交给 Agent，修改代码并热更新，然后在原位置展示修改前后的对比。

也可以录制一段操作（「你看，我点这里，再点这里，程序就卡住了，帮我修复」），把操作记录、日志和截图一起交给 Agent，尝试生成回归测试。对 Hyla 自己这样的原生 GUI 项目，可以通过 MyGo 的调试信息建立界面元素与源码之间的映射。

## 9. Agent Wormhole 跨机器工作迁移

**状态：未开始**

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

Hyla 已经有 daemon、Remote、Pocket、BeaconTower，这个方向和现有能力很契合。

## 10. Code Evolution 代码达尔文进化

**状态：已实现**

选中一个函数或者模块，告诉 Hyla：「在保证行为一致的情况下，让它尽可能快。预算 10 美元，运行两小时。」Hyla 启动持续进化实验：

```
Generation 0    ████████████████████  1250 ns/op
Generation 1    ████████████████       986 ns/op
Generation 2    ████████████           751 ns/op
Generation 3    ███████████            692 ns/op
Generation 4    ███████                438 ns/op
Generation 5    █████                  312 ns/op

Best candidate: 4.0x faster
Allocations:    12 → 0
Tests:          328/328 passed
Budget:         $7.21 / $10
```

每一代，多个 Agent 提出优化方案，自动运行 Benchmark，用固定测试和差分测试检查行为，淘汰性能退化或行为异常的版本，让下一代继承优秀方案。完整保留实验历史和可审阅的补丁。

优化目标也可以是：最小内存占用、最小二进制体积、最快启动速度、最低 CPU 占用、最少网络请求、最低 P99 延迟。

```sh
hyla evolve ./internal/daemon \
  --bench BenchmarkDispatch \
  --goal latency \
  --budget 10 \
  --duration 2h
```

**已实现**

- `hyla evolve [./pkg] --bench BenchmarkName [--goal latency|bytes|allocs] [--generations 3] [--duration 30m] [--agent '…'] [--out dir] [--json]`
- 每一代让 Agent 在当前最佳补丁的基础上继续优化，对一个顶层 benchmark 采样三次，把最佳补丁保存为 `best.patch`，历史记录在 `report.json`。包测试必须通过，补丁不会自动应用。
- `--budget <美元>`：已花费用达到预算时停止；`--price <每百万 token 美元>` 用于把 token 数换算成费用，Claude 输出的 `total_cost_usd` 直接采用；`--duration` 也会让运行停止。
- `--agents 'agent1;;agent2'`：每一代由多个 Agent 并行提案，从同一基线中选取中位数最低的方案。
- 每个候选都要与基线对比：包测试必须在 `-race` 下通过，且每个 `go test -json` 结果都要与基线一致（差分检查）。`--fuzz <FuzzName> [--fuzztime 10s]` 会对每个候选运行指定的 fuzz 目标。
- `--goal binary`：最小化编译出的包测试二进制体积，与 `latency`、`bytes`、`allocs` 并列。

## 优先级

下表是原清单对这十个设想的主观排序，难度按首个可用版本估算。

| 特性 | 惊艳程度 | 实用价值 | 实现难度 |
| --- | :---: | :---: | :---: |
| 平行宇宙编程 | ★★★★★ | ★★★★★ | 中 |
| 做梦模式 | ★★★★★ | ★★★★ | 中 |
| 推测式编程 | ★★★★★ | ★★★★★ | 中高 |
| AI 工作过程 Git | ★★★★ | ★★★★★ | 高 |
| Agent 能力交易所 | ★★★★ | ★★★★ | 中 |
| Agent 自组织团队 | ★★★★★ | ★★★★ | 高 |
| 软件自我修复 | ★★★★★ | ★★★★★ | 高 |
| 指给 AI 看 | ★★★★★ | ★★★★★ | 中高 |
| 跨机器工作迁移 | ★★★★ | ★★★★ | 高 |
| 代码达尔文进化 | ★★★★★ | ★★★★★ | 中 |

押注的三个：**Parallel Universe**、**Code Evolution**、**Dream Mode**——恰好也是已经完全实现的三个。三者可以统一成 Hyla 4.0 的主题：

> # Hyla 4.0 — Explore the possibilities.
>
> 白天，你和 AI 一起探索软件的不同未来。
> 夜晚，AI 继续寻找让软件变得更好的可能。
