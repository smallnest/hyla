---
title: 窗格间协同交互
description: Hyla 中多窗格与异构智能体之间的 5 种上下文互通与协同方式：热交接、共享上下文黑板、会话分叉、交叉审查与 CLI/路径锁。
---

# 窗格间协同交互

在一个会话里并排打开多个终端窗格跑不同智能体时（例如左边 Claude Code 设计架构，右边 Codex 编写实现），默认情况下每个窗格各自运行独立的对话上下文和进程，互不窥探——这样可以避免无脑互拷聊天记录带来的上下文污染和 Token 浪费。

当你需要让不同窗格**按需共享结论、传递上下文、分工或防撞**时，Hyla 提供了 **5 种协同交互方式**：

| 方式 | 适用场景 | 支持跨模型 | 快捷键 | CLI |
| --- | --- | --- | --- | --- |
| **1. 跨模型热交接** | 把当前窗格的近期轮次、Git 状态与目标打包交给另一位智能体 | 支持 | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd> | `hyla handoff` |
| **2. 会话共享黑板** | 同一会话多个分屏同步接口契约、设计决定与关键文件 | 支持 | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd>（信息面板） | `hyla context` |
| **3. 分叉智能体会话** | 保留完整原始对话，在同款智能体里开辟支线尝试 | 同款智能体 | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd> | — |
| **4. 异构交叉审查** | 叫另一款不同的智能体以只读模式审核当前改动 | 支持 | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>R</kbd> | `hyla review` |
| **5. CLI 互操作与路径认领** | 读屏、发指令、等待测试，以及用路径锁防止互相覆盖文件 | 支持 | — | `hyla read` / `prompt` / `claim` |
| **6. Hyla Swarm** | 主协调智能体通过 `#seq` 消息板，在多个窗格中带领按角色分工的 worker | 支持 | — | `hyla swarm` · [文档](./swarm.md) |

---

## 1. 跨模型热交接（`hyla handoff`）

当你让一个智能体理清了架构方案或排查出故障根因，想立刻把接力棒交给另一家智能体（或右侧已经开着的另一个窗格）继续写代码时，使用**热交接**。

![Hyla 跨模型热交接弹窗](./images/pane-handoff.jpg)

*打开 **窗格 › 交接给其他智能体…**，从当前窗格提取结构化简报并交给新分栏或已有窗格。*

工作原理：

1. 按 <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd>（Windows/Linux 为 <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd>）或选择菜单 **窗格 › 交接给其他智能体…**。
2. Hyla 从源窗格的对话记录中提取最近几轮的核心目标、工具动作与最终结论（跳过冗长的思考过程；普通终端或无结构化记录时自动截取屏幕末尾输出），并汇总当前 Git 分支、变更文件与会话共享黑板内容。
3. Hyla 将这份简报写成独立 Markdown 文件落盘，然后向新拆分的异构分栏（Claude Code / Codex / `agy` / OpenCode / Pi）或指定的已有窗格发送简短指令读取该文件并执行你的下一步要求，彻底避免长文本直接粘贴进终端时丢字或触发误回车。

命令行用法：

```sh
hyla handoff --to codex "按上述设计实现登录限流并补全单测"
hyla handoff --to-pane <pane-id> "参考简报继续完成第二步"
hyla handoff --turns 8 --max-chars 8000 --to claude
```

---

## 2. 会话共享黑板（`hyla context`）

当同一个会话里同时开着两三个分屏协同开发（例如后端、前端与测试各自独立推进）时，各方真正需要对齐的是**结论与契约**，而不是几十万字全量聊天流水。

![信息侧边栏里的共享上下文卡片](./images/pane-context-board.jpg)

*在右侧 **信息** 面板（<kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd>）中的 **共享上下文** 卡片，可以查看同会话各窗格发布的条目、关联文件，并一键开启 **自动摘要**。*

- **增量注入、零冗余开销**：执行过 `hyla skill setup` 后，同会话中新启动的智能体会在 `SessionStart` 自动收到当前黑板摘要；已经在运行中的 Claude Code 窗格只会在你发下一轮消息（`UserPromptSubmit`）且*其他窗格有新变更*时收到增量条目的 `<hyla-session-context>`，黑板没有变动时额外 Token 开销为 0。
- **自动轮次摘要（Auto-sync）**：在卡片顶部打开 **自动摘要**（或运行 `hyla context auto on`），每当任一智能体窗格完成一轮干活（`working → idle`）时，Hyla 会把该轮最新结论与改动文件精简写入它自己的 `auto:<pane>` 槽位，不覆盖你手动置顶的契约条目。

```sh
hyla context set api-contract "POST /v1/login 返回 {token, expiresAt}" --files internal/auth/login.go
hyla context note "已切换到 SQLite WAL 模式"
hyla context ls
hyla context auto on
hyla context rm api-contract
```

---

## 3. 分叉智能体会话（Fork）

如果你正在同一款智能体上聊着主线，突然想验证一条“万一换个方案呢”的支线思路，又不想污染主线上下文，按 **窗格 › 分叉智能体会话**（<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd>）。

Hyla 会在旁边分出一个新窗格，并调用该智能体原生的会话分叉机制（`claude --fork-session`、`codex fork`、`pi --fork`、OpenCode `session.fork` 或 `agy` `/fork`）继承 100% 原始历史对话。分叉只适用于同款智能体之间。

---

## 4. 异构对抗交叉审查（Cross-Review）

为了不让模型“左手审右手”，按 **窗格 › 使用其他智能体交叉审查**（<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd> / `Ctrl+Alt+R`，或运行 `hyla review`）。

Hyla 会故意挑选**不同于当前窗格**的另一款本机已安装智能体，在旁边的只读分栏里直接针对 `git diff` 挑刺，不继承原模型的思考偏见。详见 [多智能体竞技场与交叉审查](./arena.md)。

---

## 5. CLI 跨窗格读写与路径认领

Hyla 会自动向每个终端窗格注入 `$HYLA_SESSION` 与 `$HYLA_PANE`。运行过 `hyla skill setup` 后，窗格内的智能体可以像脚本一样读取或驱使其他窗格，并用路径锁避免踩踏文件：

![同会话左右分栏协同运行 handoff 与 context 命令](./images/pane-split-collab.jpg)

*同一会话内左右分栏配合使用 `hyla handoff`、`hyla context ls` 与 `hyla claim ls`。*

- **直接读屏、等待与发送指令**：

  ```sh
  pane=$(hyla split --down -- go test ./...)
  hyla wait "$pane" --exit || hyla read "$pane" -n 80
  hyla prompt <other-pane> "请根据上方测试失败信息修复边界条件"
  hyla diff <other-pane>
  ```

- **路径认领防改撞（`hyla claim`）**：

  ```sh
  hyla claim add "internal/auth/*" --mode block --reason "Migrating auth tokens" --ttl 1800
  ```

  当同仓库另一个窗格里的智能体尝试编辑被认领的路径时，`PreToolUse` 钩子会向其发出警告（`warn`）或直接拒绝落盘（`block`），并说明哪个窗格正占着该路径以及原因。详见 [命令行](./cli.md) 与 [护栏与工厂](./factory.md)。
