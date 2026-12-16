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
| `bfe255b` OpenCode 2.4 的会话读不到回答 | 同一段对话，无论 store 用哪种形状存（parts 内嵌 / `session_part`），读出来的 timeline 相同 | `timeline.TestPropOpenCodeInlineAndSessionPartEquivalence` |
| `e756650`、`832e269` Codex/Pi 的 chat 少轮次 | chat 视图里的轮次数与 agent 记录的轮次一致 | `feishu.TestInvariantCodexAndPiTurnCountAndOrder` |
| `1e07c35` 结束的会话恢复两次 | 一个会话最多被恢复一次（原子出队，失败回滚不丢记录） | `daemon.TestInvariantEndedResumeAtMostOnce` |
| `cc15c7d` 关闭历史时仍记录 | 只有开着 session history 才写历史 | `daemon.TestInvariantSessionHistoryOffNeverRecords` |
| `cfe66ae` 快速点击丢失 | 任意时长的点击都恰好派发一次，切换页签不丢响应 | `window.TestInvariantSettingsSidebarQuickTapNotDropped` |

## 2. 还没有测试守着的（下一步的原料）

目前本表所列回归不变式均已由测试守护；后续新增高价值 bug 修复时按同样格式补充。

## 3. 形式化清单（并发与生命周期，property 说不清）

1. **socket/lock 的所有权**：任意时刻，“持锁的 hylad”就是“socket 路径指向、能应答的
   那个”。→ **已做**：`internal/daemon/lifecycle_model_test.go` 是一个可穷举的状态机
   模型（2 个 home 的锁 + 1 条 socket 路径 + 3 个进程，start/exit/crash/repair/timeout，
   深度 9 内 BFS 全部状态）。结论有两条，都在测试里跑：
   - 有守卫时，没有任何顺序能让运行中的 hylad 变成“持锁但没人能连上”；
   - 去掉守卫，最短反例就是 `start 0; start 2`——另一 home 的 hylad 拿走了这条路径，
     正是 `4b39c21` 修的那个 bug。这同时证明了守卫是**必要的**，不只是防御。
2. **重启的可终止性**：`restart`/`takeover`/`successor` 三条路径的任意交错都以
   “旧 hylad 退出、新 hylad 持锁并应答”收尾（`fc5ba0d` 的死锁是这条的反例）。→ 待做，
   可以把上面那个模型扩成两个 home 的 successor 关系。
3. **恢复是幂等的**：恢复前会话集 = 恢复后会话集，程序集合不变。→ 待做。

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

## 5. 能删多少（量化，不是估计）

`deadcode -test ./cmd/hyla ./cmd/hyla-server ./cmd/beacontower`（三个入口都算根）：

| 项 | 值 |
|---|---|
| 从任何入口都到不了的函数 | 162 个 |
| 这些函数的行数 | 约 1,121 行 |
| 占真实代码（约 11 万行，不含 `internal/buildinfo/_hyladSource` 生成副本） | **1.0%** |

第一刀（`dda55bb`）删掉 88 个函数、净 −579 行，全量测试绿。其中 5 个又装了回去：
`deadcode -test` 只看被当作根的包的测试，**别的包的测试**用到的 API（`SearchResults`、
`searchPagesFor`、字体选项、`adblock.Hook`）它看不见——所以“工具说没人用”不等于能删，
每一批都要用编译器 + 全量测试兜一遍。

所以“删掉一半”不是清理问题，是产品问题：要动的是整块功能（`internal/beacontower`
3.4k + `internal/pocket` 914 + `internal/remote` 1.2k 的远控线、`internal/feishu` 7.5k、
树内 `plugins/` 14k），而不是死代码。能安全先删的是上面那 1,121 行，按包分：
`cli/hook.go` 98、`cli/plugin_hooks.go` 83、`feishu/fs.go` 59、
`ui/files` 44、`app/window/drop_upload.go` 36。（`app/history` 后来已整体删除。）
