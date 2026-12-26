---
title: 编程智能体
description: 让 Claude Code、Codex 等智能体在身边运行任务，并在 Hyla 中汇报进度。
---

# 编程智能体

在 Hyla 中运行的智能体可以像你一样使用 `hyla` 命令：在下方窗格里启动开发服务器、把评审交给另一个智能体、等待测试跑完，并在受阻时告诉你。

<a id="install-the-skill"></a>
## 安装技能

```sh
hyla skill setup
```

这会安装两样东西：

- **hyla** 主技能会根据日常需求推荐四个独立技能。Claude Code 从 `~/.claude/skills/` 读取，其他受支持的智能体共享 `~/.agents/skills/`。
- 一个**钩子**，在智能体开始会话时运行。它告诉智能体自己位于哪个 Hyla 会话和窗格，省得它花时间去查；如果会话还没有名字，就让智能体按任务给它命名，例如 `fix-login-redirect`，不用你动手。它还会把智能体自己的会话告诉 Hyla，这样 hylad 重启后（比如电脑重启之后），智能体就能[接上之前的对话](./sessions.md#hylad)。

对于你已安装的智能体，钩子会放在各自查找钩子的位置：

| 智能体      | 钩子位置                                              |
| ----------- | ----------------------------------------------------- |
| Claude Code | `~/.claude/settings.json` 中的 `SessionStart`、`UserPromptSubmit`、`Stop`、`SubagentStart` 和 `SubagentStop` 钩子 |
| Codex       | `~/.codex/hooks.json` 中的 `SessionStart` 钩子         |
| Pi          | 扩展 `~/.pi/agent/extensions/hyla.ts`                  |
| OpenCode    | 插件 `~/.config/opencode/plugins/hyla`                 |
| Pigo | `~/.pigo/config.json` 中的 `SessionStart`、`PreToolUse` 和 `Stop` 钩子 |

如果 `CLAUDE_CONFIG_DIR`、`CODEX_HOME`、`PI_CODING_AGENT_DIR`、`XDG_CONFIG_HOME` 或 `PIGO_HOME` 改变了智能体文件的位置，Hyla 会跟着走，并且不会改动各设置文件里的其他内容。

对 [飞书](./feishu.md) 会话，Claude Code 和 Pigo 还会得到一个 `Stop` 钩子。每轮结束时，钩子把智能体的最后一条消息写到机器人交给该窗格的文件里。机器人回复这条消息，而不是终端画面里的内容。重新运行 `hyla skill setup` 即可启用。其他智能体仍使用终端文本。

传入 `--agent` 并指定 `claude`、`codex`、`pi`、`opencode` 或 `pigo`，可以只为一个智能体安装。只需安装一次：技能是指向 Hyla 自己那份副本的链接，会随 Hyla 更新而更新；Pi 和 OpenCode 的插件，Hyla 也会保持为最新。`hyla skill status` 会告诉你各部分是否为最新。

hylad 第一次发现某个智能体在启动时缺少 hook，会自己安装它，这样该窗格就能分叉和恢复这个智能体的会话。

```sh
hyla skill status    # 已安装什么，是否为最新
hyla skill show hyla
hyla skill show pane-swarm
hyla skill remove    # 卸载技能和钩子
```

钩子只对安装之后启动的智能体会话生效，而且智能体可能会先征求你的同意：

- **Claude Code** 只在你信任的文件夹中运行钩子。
- **Codex** 会请你批准新钩子：用 `/hooks` 批准 Hyla 的钩子。
- **OpenCode** 在其后台服务启动时加载插件：趁没有会话在忙时，运行一次 `opencode service restart`。

OpenCode 在后台服务而非窗格中运行智能体的命令，所以这些命令拿不到 `HYLA_SESSION` 和 `HYLA_PANE`。Hyla 会改为把窗格告诉智能体，由它显式指定为目标。出于同样的原因，OpenCode 智能体执行的 `hyla report` 无法到达它的窗格。

在 Hyla 之外，钩子什么也不做。

## 选择智能体工作流

**会话 → AI 工作台** · 按 Cmd/Ctrl+Shift+I，输入“给我三个搜索方案”，复制推荐的提示词，粘贴给智能体。以下示例对应当前源码。

运行 `hyla skill setup` 后新开智能体会话。工作台按本地关键词推荐，你可以任选一行复制自己的需求，留空则复制该行示例。粘贴后先检查再发送。若智能体不支持斜杠调用，在它的技能列表中选择同名技能。

右侧工具独立打开。竞技场用于设置竞赛，梦境评审和 Swarm 消息板查看已有任务。Wormhole 只复制 `hyla help wormhole`，不会传文件。运行 `hyla skill status` 核对安装状态，`conflict` 表示已保留同名技能，可用 `hyla skill show dream` 查看内置指南。

| 发给智能体的示例 | 指南 | 起步命令 |
| --- | --- | --- |
| `/universe 给我三个搜索方案并比较` | [Parallel Universe](./universe.md) | `hyla universe preview <id> --pane` |
| `/dream 今晚 23 点跑测试，先预演` | [Dream Mode](./dream.md) | `hyla dream start --at 23:00 --dry-run` |
| `/wormhole 换台电脑继续开发` | [Agent Wormhole](./wormhole.md) | `hyla help wormhole` |
| `/pane-swarm 把接口和测试分工并行开发` | [Hyla Swarm](./swarm.md) | `hyla swarm status` |

## 智能体能做什么

在身边运行任务：

```sh
hyla split --down -- npm run dev
hyla new -n review -- claude
```

操控它并读取结果：

```sh
hyla prompt review "review the changes in src/auth"
hyla wait tests --for idle,error --timeout 10m
hyla read tests -n 60
```

在旁边跑测试，并读取失败信息：

```sh
pane=$(hyla split --down -- go test ./...)
hyla wait "$pane" --exit || hyla read "$pane" -n 80
```

告诉你进展如何：

```sh
hyla report working "Migrating the database" --progress 40
hyla report blocked "Approve the production deploy?"
hyla report done "Deployed to staging"
```

`blocked` 报告会把会话变为*等待中*并通知你，所以智能体只应在离开你就无法继续时使用它。

## 远程控制

开启**远程控制**后（默认开启，位于**设置 › 智能体**），智能体还能操控应用本身：用 `hyla focus` 显示某个会话，或用 `hyla do` 执行菜单操作。设置 `remote-control = false` 可将其关闭，让智能体只能操作自己的会话。

## 环境变量

每个窗格都会获得：

| 变量           | 值                             |
| -------------- | ------------------------------ |
| `HYLA_SESSION` | 窗格所在会话的 id              |
| `HYLA_PANE`    | 窗格的 id                      |

检查 `$HYLA_PANE` 即可判断脚本是否运行在 Hyla 中。
