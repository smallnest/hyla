---
title: Dream Mode（夢見モード）
description: あなたが眠っている間に Hyla が隔離された worktree で自分で改善点を見つけ、試し、検証します。朝のレポートを読み、夢をレビューし、元の記録の隣で実験をリプレイできます。
---

# Dream Mode（夢見モード）

次のローカル時刻 23:00 に一度実行するには `hyla dream start --at 23:00 --max-tokens 80000 --max-cost-usd 2` を使います。デーモンを起動したままにしてください。`hyla dream stop <id>` で取り消せます。予算は Claude のタスクごとに適用されます。費用は Claude が制限します。入力、出力、キャッシュのトークンはメッセージ単位の報告で確認するため、最後の応答で超過する場合があります。「セッション → 夢のレビュー」で状態、ブランチ、使用量を確認し、再実行できます。

あなたが眠っている間に、Hyla が解決する価値のある問題を自分で見つけます。Factory はユーザーから Issue を受け取るのに対し、Dream Mode はプロジェクトからタスクを自ら選び、隔離された worktree で作業し、朝のレポートを残します。既定では何もマージも公開もしません。

## 使う場面

- **夜間の改善**：寝る前に dream を開始し、朝にレポートを読む。
- **テストと品質の点検**：足りないテストを補い、フレーキーな失敗を探し、境界条件の欠陥を探す。
- **安全な探索**：各タスクには独自の worktree とブランチがある。残すものを決めるのはあなた。

## モード

| モード | 目標 |
| --- | --- |
| `performance` | ボトルネックを見つけ、計測して最適化する |
| `quality` | 欠陥と境界条件を見つける |
| `testing` | 足りないテストを補い、フレーキーな失敗を探す |
| `architecture` | より単純な設計を探る |
| `feature` | 現在の状態から新機能をプロトタイプする |
| `wild` | 誰も思いつかなかった着想に挑戦する |

## 仕組み

各タスクは Factory の worktree でエージェントを動かし、タスクごとの上限（分数、出力サイズ、繰り返しエラーの回数）に加えて、任意の `--max-memory-mb` と `--max-cpu-percent` がかかります。プロセスツリーが上限を超えるとそのタスクは中断されます。任意の `--cmd` 検証コマンドで結果を確認できます。各タスクの結論は次の 3 つです：

- **candidate**：エージェントがファイルを変更した（検証コマンドを設定した場合は、それも通過した）。
- **clean**：変更は必要なかった。
- **failed**：エージェントが失敗した、または検証コマンドが失敗した。

dream の実行中、Hyla の縁のカエルは眠ります。目を閉じてゆっくり呼吸し、頭上の思考バブルに研究中の問いを表示します。

## 朝のレポートと Review Dreams

```sh
hyla dream report [run-id]        # 既定：最新の実行
hyla dream report --pane          # Hyla のファイルペインでレポートを開く
hyla dream review [run-id]        # Review Dreams：タスクごとの判定と変更ファイル
hyla dream review --pane          # 同上、ファイルペインで開く
hyla dream review --json          # 機械可読な出力
```

朝のレポートは 1 行の要約から始まります：

```text
Found: 6 tasks · 2 candidates · 3 clean · 1 failed
```

candidate の行には変更ファイル、追加・削除行数、コミット数が表示されます。`review` はさらに diff の確認コマンドと、タスクをリプレイするコマンドを出力します。`--pane` はレポートを `<ユーザーキャッシュ>/hyla/dreams/` に書き、ファイルペインとして開きます。`HYLA_PANE` が設定されていれば現在のペインの隣に split し、なければ新しいセッションで開きます。

## 実験のリプレイ

```sh
hyla dream replay <run-id> [task|index] [--agent name] [--prompt text] [--focus]
```

リプレイは、選んだエージェント（既定は元のエージェントとプロンプト）で dream タスクを新しい worktree で再実行します。同時に元の実験の記録（タスク、状態、エラー、変更ファイル、プロンプト）を表示する要約ファイルペインを開きます。失敗したタスクを別のモデルで再試行するのに使えます。

## 例

```sh
hyla dream start --modes quality,testing --cmd "go test ./..." --max-minutes 45
hyla dream start --modes performance --max-memory-mb 2048 --max-cpu-percent 300
hyla dream ls
hyla dream report --pane
hyla dream review
hyla dream replay <run-id> 2 --agent codex --focus
```

リソース制限には互換性のある `ps` が必要です。RSS の上限超過が 1 回、CPU の上限超過が連続 4 回、または計測の失敗でタスクが停止します。計測間隔内の短いピークは検出できない場合があります。

レビューの表は次のようになります：

```text
Review Dreams · fac_1a2b · done
#  TASK                                  STATUS        VERDICT    FILES  +LINES  -LINES  COMMITS  BRANCH
1  add missing edge-case tests           check passed  candidate  2      +48     -3      1        dream/1
2  fix flaky TestSyncOrder               check passed  clean      0      +0      -0      0        dream/2
```

続けて `review` が各 candidate の変更ファイルと review・replay コマンドを表示します。
