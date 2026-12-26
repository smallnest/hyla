---
title: Hyla Swarm（マルチエージェント・スウォーム）
description: 現在の coding agent をコーディネーターとして、隣接ペインで複数の異なる役割・モデルの agent を協調させます（Antigravity /swarm 準拠）。
---

# Hyla Swarm

Hyla Swarm は Antigravity の `/swarm` オーケストレーションを Hyla のターミナルペインに統合した機能です。**現在のペインの coding agent（`$HYLA_PANE`）がコーディネーター（`@coordinator`）**となり、隣接ペインで複数の coding agent（`claude`、`codex`、`agy`、`opencode`、`pi`、`pigo`）に異なる役割を与えて、連番 `#seq` 付きの共有メッセージボードで協調させます。

## デスクトップのボード

「セッション → Swarm ボード」または `hyla do swarm.open` で開きます。活動中のグループごとに目標、メンバー、役割、直近 50 件までの投稿を確認できます。更新すると新着が表示されます。画面からの投稿はユーザー名義です。ワーカーは自分のペインで `hyla swarm post` を使います。

## 主な用途

- **役割分担による並列開発**：コーディネーターが全体設計を担い、各ペインがバックエンド・フロントエンド・検証・ドキュメントを分担します。
- **クロスモデル協働**：役割ごとに最適なエージェント／モデルを選べます。
- **安全な同時編集**：`--files` でパス占有（Path Claim）を自動登録し、`--workspace worktree` で独立した git worktree に隔離できます。

## 仕組み

1. **現在の Agent がコーディネーター**：`hyla swarm init`（または最初の `hyla swarm add`）で現在のペインを `@coordinator` に登録します。`done` / `close` を実行してもコーディネーターペインは閉じません。
2. **ペイン自動分割と独立ブリーフ**：`hyla swarm add` は独立した Markdown ブリーフを作成し、最初のワーカーを右側に、以降のワーカーを下方向に並べて起動します。
3. **連番 `#seq` メッセージボード**：`@mention` と `#channel` に対応し、`hyla swarm post`、`hyla swarm send`、`hyla swarm board`、ブロッキング型の `hyla swarm wait` で連携します。
4. **Hook による差分注入**：`SessionStart` と `UserPromptSubmit` hook がロスターと未読メッセージを自動的にエージェントへ渡します。
5. **停滞診断（Stall Detection）**：全メンバーが非 `working` の場合、`unread_coordinator`、`unanswered_mention`、`exited_silent`、`all_idle` を優先順で検出します。

## 使い方

### `/pane-swarm` skill から起動する

`hyla skill setup` を実行すると、`hyla` skill と独立した `/pane-swarm` skill（`~/.claude/skills/pane-swarm` と `~/.agents/skills/pane-swarm`、各 coding agent 組み込みの `/swarm` との衝突を避ける名前）の両方がインストールされます。Hyla ペイン内の Claude Code、Codex、Antigravity、OpenCode、Pi、Pigo で `/pane-swarm <タスク>` と入力すれば、現在のエージェントがコーディネーターとして複数ペインを編成します。

```sh
hyla skill show pane-swarm
```

### CLI から操作する

```sh
# 現在のペインをコーディネーターとして開始
hyla swarm init "Auth Migration" --goal "JWT への移行とテスト追加"

# 役割・エージェントを指定してワーカーを追加
hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" \
  "JWT 署名とミドルウェアを実装する"
hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree \
  "ログインフローを更新する"
hyla swarm add qa --role "Verifier" --agent agy --channels qa \
  "go test ./... を実行して結果を報告する"

# 状態確認・待機・通知・概要表示
hyla swarm status
hyla swarm wait --mentions --timeout 20m
hyla swarm board --unread
hyla swarm send api "アクセストークンの有効期限を 15 分に変更してください"
hyla swarm overview --open

# 終了（コーディネーターペインは維持）
hyla swarm kill qa
hyla swarm done "認証移行が完了し、テストも通過"
```

## 主なフラグ

| コマンド | 主なオプション |
| --- | --- |
| `add` | `--role`、`--agent`、`--model`、`--workspace inherit\|worktree`、`--base`、`--fork <member>`、`--files`、`--channels`、`--direction`、`--anchor`、`--count N`、`--tasks a,b`、`-- <cmd…>` |
| `board` | `--since N`、`--unread`、`--channel c`、`--all-channels`、`--mentions`、`--peek`、`--limit N`、`--json` |
| `post` / `send` | `--to <member>`、`--channel c`、`--wake`（`send` は常に `--wake` と `@worker` を設定し、`working` のペインを中断せず、`@coordinator` にも入力しない） |
| `wait` | `--since N`、`--mentions`、`--channel c`、`--worker <name>`、`--idle`、`-t <dur>` |
| `overview` | `--open` で、ロスター・停滞状態・最近の投稿を表示する Markdown ファイルペインを開くか再利用する |
| `kill` / `done` / `close` | `--remove-worktree(s)`、`--force`、`--keep-panes`（`done` のみ） |
