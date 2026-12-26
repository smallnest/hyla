---
title: Agent Wormhole 跨机器工作迁移
description: 通过私有目录迁移 Git 历史、暂存和未暂存修改，并按需携带任务上下文。
---

# Agent Wormhole 跨机器工作迁移

本文对应当前源码。运行 `hyla help wormhole`，确认本机版本支持该命令。

要在另一台机器的新工作目录继续任务，可以使用 Wormhole。如果想通过 SSH 操作原会话，请看[远程机器](./remote.md)。

## 在源机器打包

先保存编辑器里的内容，暂停正在写文件的任务。在项目根目录运行命令，目标须为仓库外尚不存在的目录。源会话会继续运行。

```sh
hyla wormhole pack ../transfer --repo . --from "$HYLA_PANE" --task "补完登录测试"
```

省略 `--from` 可排除时间线。用 `hyla ls` 查找其他窗格的 ID。省略 `--repo` 时使用所选窗格的目录或当前目录。

| 文件 | 内容 |
| --- | --- |
| `head.bundle` | 从 HEAD 可达的 Git 历史 |
| `index.patch` | 已暂存的修改 |
| `work.patch` | 未暂存修改及未被忽略的未跟踪文件 |
| `context.json` | 分支、提交、任务和可选的顶层时间线回合 |

检查全部四个文件。历史、补丁和提示词中都可能包含密钥。包本身未加密，请通过安全渠道自行把整个目录传到可信机器。

## 还原并核对

两台机器都需安装 Git。请在目标机指定一个尚不存在的目录。

```sh
hyla wormhole open ./transfer ./new-project
git -C ./new-project status --short
git -C ./new-project diff --cached --stat
git -C ./new-project diff --stat
```

如需导入时启动新智能体，在 open 命令后加 `--agent claude`。智能体会读取 `.git/hyla-context.json`。依赖、本地配置和子模块工作区需单独恢复。推送前核对 Git 远端。运行中的进程和登录状态不会迁移。
