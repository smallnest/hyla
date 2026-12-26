---
title: Hyla Swarm 多智能体协作群
description: 以当前 coding agent 为主协调者，在相邻窗格中调度多个不同角色和模型的 coding agent 协同工作（基于 Antigravity /swarm 理念）。
---

# Hyla Swarm 多智能体协作群

Hyla Swarm 将 Antigravity 的 `/swarm` 编排机制带入 Hyla 的终端窗格。**当前窗格里的 coding agent（`$HYLA_PANE`）作为主 Agent（`@coordinator`）**，在相邻窗格中启动多种 coding agent（`claude`、`codex`、`agy`、`opencode`、`pi`、`pigo`）担任不同角色，通过带序号的 `#seq` 共享消息板协同完成任务。

## 桌面消息板

打开「会话 → Swarm 消息板」或运行 `hyla do swarm.open`。每个活跃协作群会显示目标、成员、角色和最近 50 条消息。刷新可查看新消息。桌面发帖以用户身份发送，智能体则在自己的窗格中使用 `hyla swarm post`。

## 适用场景

- **多角色并行协作**：主 Agent 负责整体方案与集成，子窗格分别负责后端、前端、测试与文档。
- **跨模型优势互补**：按角色选择不同 Agent 和模型（如 Claude Code 负责设计、Codex 负责实现、Antigravity 负责验证）。
- **安全并发修改**：通过 `--files` 自动注册路径占用（Path Claim）避免冲突，或使用 `--workspace worktree` 为 worker 分配独立 git worktree。

## 工作机制

1. **当前 Agent 为主协调者**：`hyla swarm init`（或首次 `hyla swarm add`）将当前窗格登记为 `@coordinator`。`done` 或 `close` 不会关闭主窗格。
2. **自动分屏与独立任务书**：每次 `hyla swarm add` 会生成独立的 Markdown brief（目标、角色、队友列表、占用文件、分支及协作命令），并在右侧/下方自动切出窗格（第一个 worker 右侧 split，后续 worker 向下堆叠）。
3. **带序号 `#seq` 的共享消息板**：支持 `@mention` 定向通知与 `#channel` 频道隔离，通过 `hyla swarm post`、`hyla swarm send`、`hyla swarm board` 与阻塞式 `hyla swarm wait` 通信。
4. **Hook 增量注入**：`SessionStart` 与 `UserPromptSubmit` hook 会自动将 swarm 成员列表与未读板消息注入 Agent 上下文，避免盲目轮询。
5. **停滞诊断（Stall Detection）**：`hyla swarm status` 和 `hyla swarm overview` 会在无成员处于 `working` 时按优先级检测 `unread_coordinator`、`unanswered_mention`、`exited_silent`、`all_idle`。

## 基本用法

### 通过 `/pane-swarm` skill 触发

执行一次 `hyla skill setup` 会同时安装 `hyla` skill 与独立的 `/pane-swarm` skill（`~/.claude/skills/pane-swarm` 和 `~/.agents/skills/pane-swarm`，避免与各 coding agent 自带的 `/swarm` 命令冲突）。在任意 Hyla 窗格中运行的 Claude Code、Codex、Antigravity、OpenCode、Pi 或 Pigo 里直接输入 `/pane-swarm <任务>`，即可由当前 Agent 作为主协调者启动多窗格协作群。

查看内置 skill 内容：

```sh
hyla skill show pane-swarm
```

### 通过 CLI 手动编排

```sh
# 以当前窗格为主 Agent 启动 swarm
hyla swarm init "Auth Migration" --goal "将登录会话迁移至 JWT 并补齐测试"

# 在相邻窗格添加不同角色的 coding agent
hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" \
  "实现 JWT 签发与校验中间件"
hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree \
  "更新前端登录流程以保存 token"
hyla swarm add qa --role "Verifier" --agent agy --channels qa \
  "运行 go test ./... 并汇报失败项"

# 按切片批量启动多个同角色 worker
hyla swarm add fix --role "Bug Fixer" --agent codex --tasks "parser,lexer,codegen" \
  "修复各自负责包的边界问题"

# 查看状态、等待汇报、发送指令与打开总览
hyla swarm status
hyla swarm wait --mentions --timeout 20m
hyla swarm board --unread
hyla swarm send api "将 access token 有效期改为 15 分钟"
hyla swarm overview --open

# 结束并清理子窗格（保留主 Agent 窗格）
hyla swarm kill qa
hyla swarm done "认证迁移已完成并通过测试"
```

## 常用参数

| 子命令 | 主要参数 |
| --- | --- |
| `add` | `--role`、`--agent`、`--model`、`--workspace inherit\|worktree`、`--base`、`--fork <member>`、`--files`、`--channels`、`--direction`、`--anchor`、`--count N`、`--tasks a,b`、`-- <cmd…>` |
| `board` | `--since N`、`--unread`、`--channel c`、`--all-channels`、`--mentions`、`--peek`、`--limit N`、`--json` |
| `post` / `send` | `--to <member>`、`--channel c`、`--wake`（`send` 自动 `@worker` 并唤醒空闲窗格；不会打断 `working` 窗格，也不会向 `@coordinator` 键入） |
| `wait` | `--since N`、`--mentions`、`--channel c`、`--worker <name>`、`--idle`、`-t <dur>` |
| `overview` | `--open` 在相邻 file pane 中打开或复用 Markdown 总览 |
| `kill` / `done` / `close` | `--remove-worktree(s)`、`--force`、`--keep-panes`（仅 `done`） |
