---
title: Parallel Universe（並列宇宙プログラミング）
description: 同じプロンプトで複数のエージェントを並列に動かし、リアルタイムのメトリクスとバックエンドの応答を比較し、各レーンの良い部分を 4 つ目のバージョンへ合成します。
---

# Parallel Universe（並列宇宙プログラミング）

Write once. Explore every possibility.

Parallel Universe は 1 つのプロンプトを複数のエージェントに同時に渡します。各エージェントは自分のブランチと worktree で作業し、Hyla は結果を並べて表示します。フロントエンドならブラウザーで並べてプレビューし、バックエンドなら同じリクエストの応答を比較します。気に入った部分が見えたら、`Combine` が 4 つ目のエージェントを起動して新しいバージョンを作ります。

## 使う場面

- **デザインの選択肢を比べる**：1 つのプロンプトで、まったく違う 3 つのホームページ案を作る。
- **バックエンドの挙動を比べる**：同じリクエストを複数の実装に送り、ステータス・レイテンシ・本文を比べる。
- **失敗を恐れない実験**：各レーンは独自の worktree を持ち、選ぶまで何もマージされない。

## 仕組み

各レーンは独自の worktree にあるエージェントセッションです（ブランチ `arena/<id>/<agent>`）。`hyla universe preview` が開くページでは、各レーンのスクロール・クリック・マーク付き検索を同期でき、さらに次の機能があります。

- **メトリクスパネル**：各レーンにテスト結果、メモリ（RSS）、レイテンシ、変更行数、コミット数を表示し、2 秒ごとに `/universe/metrics` から更新します。
- **リクエスト比較**：メソッドとパス（必要なら本文）を入力すると、Hyla がすべてのレーンに同じリクエストを送り、ステータス・レイテンシ・応答本文を並べて表示します。すべてのレーンで応答が同じ場合はそのように示します。
- **Combine**：各レーンから何を取りたいかを入力すると、Hyla は各レーンの worktree を読むエージェントを起動し、新しい Hyla セッションでブランチ `arena/<id>/combine` を作ります。

`HYLA_PANE` が設定されていれば、`--pane` は現在のペインの隣にブラウザーペインを split で開きます。設定されていなければ新しいセッションで開きます。

## 使い方

```sh
# 3 つのエージェントを同じプロンプトで競走させ、検証コマンドを付ける
hyla arena start --agents claude,codex,opencode --test "go test ./..." \
  "ホームページをまったく違う 3 案にデザインし直して"

# 各レーンに必要な起動コマンド。{port} はレーンごとに置き換えられる。
# 検証結果がまだなければアリーナの --test コマンドが自動実行される。--test "<cmd>" で明示指定もできる。
hyla universe preview <arena-id> --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --pane

# 欲しい部分を組み合わせて 4 つ目のバージョンを作る
hyla universe combine <arena-id> "A のナビゲーションバー、B のレイアウト、C の配色"
```

プレビューページでは：

1. 各レーンカードの **Tests**、**Memory**、**Latency**、**Changes**、**Commits** を比べます。
2. バックエンドを比べるには、**Request** にメソッドとパス（必要なら本文）を入力し、**Send** を押します。
3. **Combine** に各レーンから取りたいものを書き、**Combine** を押します。Hyla は新しいセッション、ペイン、ブランチ、worktree を表示します。

## 例

```text
$ hyla arena start --agents claude,codex --test "go test ./..." "ログインハンドラにレート制限を追加して"
arena 3f2a91c0  status: running

$ hyla universe preview 3f2a91c0 --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --test "go test ./..." --pane
tests: 2 lanes passed
preview: http://127.0.0.1:49213/  (browser pane pane 9c4e1b2)
```

レーンがリクエストに応答し始めると、リクエスト比較は次のように表示します：

```text
GET /api/health                          すべてのレーンで応答が同じ
claude  200   3 ms   {"ok":true}
codex   200   6 ms   {"ok":true}
```

続いて `Combine` が新しいセッションを作ります：

```text
combine session wf7b1c2d  pane 4d8f0a1  branch arena/3f2a91c0/combine
```
