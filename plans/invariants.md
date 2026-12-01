# 不变式与 property 测试

这张表把修过的 bug 还原成它违反的不变式，并记下现在由什么测试守着。没有列进
“已覆盖”的，就是还没有东西替你担保——它们和它们的形状决定了下一步做什么。

方法：每个 `fix(...)` 提交问三个问题——(1) 当时什么地方“本来应该一直成立”被打破
了？(2) 这个性质能用输入/输出或两步操作对比说清吗？(3) 说清了的，写成 property 或
不变量测试；说不清的（时序、并发），进第 3 节的形式化清单。

## 1. 已由 property 守着

| bug 提交 | 不变式 | 测试 |
|---|---|---|
| `18d20e5` 一个永不结束的输入不再卡住 Feishu 命令 | 一行超过上界必须被拒绝且立即返回，不能等一个永远不来的换行 | `proto.TestPropReadLineRefusesPastTheBound`、`TestPropReadLineGivesBackLines` |
| `f1a26f2` beacontower 协议/配置加固 | 配置里的 listener 读出来再写回去必须不变（重写配置不能改变监听目标），且端口总是可 bind 的 | `remote.TestPropParseListenIsStable`、`TestPropParseListenTakesABindablePort`、`TestPropParseListenReadsWhatIsWritten` |
| `a3e3588` OSC 7577 恢复命令 | 终端输出被任意切分成若干次读取，扫到的 OSC 序列与一次性读完完全一致；任意字节不得 panic；序列在流里出现几次就报几次 | `daemon.TestPropOSCScannerIgnoresReadBoundaries`、`TestPropOSCScannerTakesAnyBytes`、`TestPropOSCFindsEverySequenceItKeeps`、`TestPropOSCBodiesOutliveTheRead` |
| `4b39c21` 抢走正在应答的 socket | 一条 socket 路径上，有 daemon 应答就不得被替换 | `daemon.TestAnswered`（+ 双 daemon 手工验证） |

## 2. 还没有测试守着的（下一步的原料）

| bug 提交 | 不变式 | 怎么测 |
|---|---|---|
| `bfe255b` OpenCode 2.4 的会话读不到回答 | 同一段对话，无论 store 用哪种形状存（parts 内嵌 / `session_part`），读出来的 timeline 相同 | 两份 fixture 跑同一断言（差一个 store 形状） |
| `e756650`、`832e269` Codex/Pi 的 chat 少轮次 | chat 视图里的轮次数与 agent 记录的轮次一致 | 用真实 transcript 造 fixture，断言首/末轮与数量 |
| `1e07c35` 结束的会话恢复两次 | 一个会话最多被恢复一次（幂等） | 两次调用 `restore` 后状态相同；形式化见第 3 节 |
| `cc15c7d` 关闭历史时仍记录 | 只有开着 session history 才写历史 | 属性：写历史 ⇒ 开关为真 |
| `cfe66ae` 快速点击丢失 | 任意时长的点击都恰好派发一次 | 在 `ui.NewTester` 里注入极短 press/release |

## 3. 形式化清单（并发与生命周期，property 说不清）

1. **socket/lock 的所有权**：任意时刻至多一个 hylad 持锁且应答该 socket 路径；
   “应答”与“持锁”不会分离。→ TLA+ 或 Go 状态机模型 + `-race`。
2. **重启的可终止性**：`restart`/`takeover`/`successor` 三条路径的任意交错都以
   “旧 hylad 退出、新 hylad 持锁并应答”收尾，不停在任何中间态（`fc5ba0d` 的死锁
   是这条的反例）。→ TLA+，并给出最短反例路径。
3. **恢复是幂等的**：恢复前会话集 = 恢复后会话集，程序集合不变。

## 4. 帧渲染的基线（性能工作的起点）

`internal/ui/chat` 里新增的 benchmark，1200×800、scale 2、60 轮 / 380 行的对话：

| benchmark | 每帧 |
|---|---|
| `BenchmarkChatFrame`（agent 每次流式更新最后一行） | **4.86 ms** |
| `BenchmarkChatFrameStill`（这一帧没有变化） | 0.25 ms |

60 fps 的预算是 16.7 ms，也就是说这条路径上 4.86 ms 里 85% 以上是“一行变了导致整帧
重建 + 重排 + 重绘”。70 次采样的 CPU profile 里，Hyla 自己的热区是
`chat.lines`（21% cum）和 `chat.rail`（13% cum，其中 `oneLine` 单独 8%）——rail 每帧给
每个 turn 重算预览文本；其余是 mygo 的 `flexLayout` / `textForeground`。
