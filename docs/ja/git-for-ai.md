---
title: Git for AI（AI 作業の Git）
description: ターンごとのエージェントのチェックポイントを、操作できる AI 作業の履歴にします。1 ターンの cherry-pick、区間の rebase、最初の悪いターンの bisect、別エージェントでの replay、行を指示まで辿る blame ができます。
---

# Git for AI（AI 作業の Git）

チェックポイントは、各ターンの編集が始まる前の working tree を git のツリーとして記録します。Git for AI はそれらを操作できる履歴として扱います：

- **Fork**——任意の履歴ノードから新しい worktree で続ける。
- **Cherry-pick**——あるターンの変更を別の working tree に取り込む。
- **Rebase**——ターンの区間を新しいベースの上で新しい worktree に再適用する。
- **Bisect**——検証コマンドが失敗し始めるターンを二分探索で見つける。
- **Replay**——チェックポイントのツリーから、別のエージェントで元の指示を再実行する。
- **Blame**——ある行を生んだターン、セッション、指示を見つける。

従来の Git が「コードがどう変わったか」を記録するのに対し、これは「なぜそう変わったか」を記録します。

## 使う場面

- **実験で壊れたとき**：`bisect --cmd "go test ./..."` がビルドを壊したターンを教える。
- **あるターンの変更を別の場所へ**：`cherry-pick` が 1 ターンの diff を現在のブランチやペインの working tree に適用する。
- **別のモデルで再挑戦**：`replay` がそのターンのツリーを復元し、新しいエージェントで元の指示を再実行する。
- **既存コードの理解**：`blame` がその行を作ったユーザー指示とセッションを表示する。

## 使い方

```sh
hyla checkpoint ls                               # スナップショットを新しい順に一覧
hyla checkpoint create --label "リファクタ前"     # 手動スナップショット
hyla checkpoint restore <id>                     # working tree を復元（安全バックアップを保存）
hyla checkpoint fork <id> --branch exp/alt       # スナップショットから worktree セッションを開く

hyla checkpoint cherry-pick <id> [--target pane|dir]
hyla checkpoint rebase <to-id> [--from <id>] [--base rev] [--branch name]
hyla checkpoint bisect [--from <id>] [--to <id>] --cmd 'go test ./...' [--timeout 5m]
hyla checkpoint replay <id> [--agent codex] [--prompt "…"] [--branch name]
hyla checkpoint blame internal/daemon/factory.go:154 [--line 154] [--target pane|dir]
```

## 各コマンドの仕組み

- **cherry-pick**：あるチェックポイントとその前のチェックポイント（なければ空ツリー）の diff を計算し、対象の working tree を安全バックアップとしてスナップショットしてから diff を適用します。`--target` の既定は現在のディレクトリで、ペイン ID も受け付けます。
- **rebase**：`--from`（既定は `<to>` の 1 つ前のチェックポイント）から `<to>` までの diff を取り、新しい worktree セッションで `--base`（既定 `HEAD`）の上に適用します。元のブランチには触れません。
- **bisect**：各チェックポイントのツリーを一時ディレクトリにチェックアウトし、`--timeout` を付けて `--cmd` を実行します。最新が通ればすべて通り、最古が失敗すれば最初のチェックポイントが悪いものです。それ以外は二分探索で最初の悪いチェックポイントと最後の良いチェックポイントを見つけます。
- **replay**：チェックポイントのツリーを新しい worktree に復元し、そこでエージェントを起動します。既定のプロンプトは、そのチェックポイントの元になったタイムラインのターンにある指示です。
- **blame**：現在のファイルのその行を読み、同じテキストがすでに存在していた最初のチェックポイントを見つけます。チェックポイント ID と判定ラベル、セッション、ペイン、エージェント、タイムライン上で最も近い指示を表示します。

## 例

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

## 補足

- 自動チェックポイントは、セッションが idle から working に変わるとき、そのターンの編集前に記録されます。手動スナップショットは `checkpoint create` を使います。
- restore と cherry-pick は常に安全バックアップのチェックポイントを残します。`checkpoint restore <backup>` で元に戻せます。
- チェックポイントは git リポジトリのルートごとに属します。`blame` と `bisect` は同じリポジトリのチェックポイントだけを対象にします。
