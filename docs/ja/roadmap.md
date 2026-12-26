---
title: 機能ロードマップ
description: Hyla が次に目指すもの——4 のアイデアと、それぞれが今どこまで実装されているか。
---

# 機能ロードマップ

[AI ワークスペース](./agents.md) · Cmd/Ctrl+Shift+I で「検索画面の案を3つ比較」と入力し、おすすめの指示をエージェントに貼り付けます。例は現在のソースに対応しています。

各機能には現在の実装状況を記しています：

| マーク | 意味 |
| --- | --- |
| **実装済み** | 中核は動作する。細かい磨きが残る程度。 |
| **一部実装** | 基礎はあるが、足りない部分を個別に列挙。 |
| **未着手** | アイデアのみ。 |

## 一覧

| # | 機能 | 状態 | 場所 |
| --- | --- | --- | --- |
| 1 | Parallel Universe（並列宇宙プログラミング） | 一部実装 | `hyla arena`、`hyla universe` · [ドキュメント](./universe.md) |
| 2 | Dream Mode（夢見モード） | 一部実装 | `hyla dream` · [ドキュメント](./dream.md) |
| 3 | Agent Wormhole（マシン間の作業移行） | 一部実装 | `hyla wormhole` · [Agent Wormhole](./wormhole.md) |
| 4 | Hyla Swarm（マルチエージェント・スウォーム） | 実装済み | `hyla swarm` · [ドキュメント](./swarm.md) |

## 1. Parallel Universe（並列宇宙プログラミング）

**状態：一部実装**

Write once. Explore every possibility.

プログラマーが製品のいくつもの未来を同時に体験できるようにします。たとえば「このプロジェクトのホームページを、まったく違う 3 案にデザインし直して」と入力すると、Hyla は 3 つのエージェントを別々の worktree で起動し、それぞれが実装・ビルド・サーバー起動まで行い、結果を並べて表示します。

- A のページでログインをクリックすると、B・C でも同じ操作が同期して実行される。
- 3 つのバージョンが同時にスクロール・入力・遷移する。
- 性能・メモリ・テスト結果をリアルタイムに比較する。
- 「A のナビゲーションバー、B のレイアウト、C の配色」と伝えれば、エージェントが 4 つ目のバージョンを合成する。
- 同じ考え方はバックエンドにも使える：3 つの実装に同じリクエストを送り、応答と性能を比較する。

**実装済み**

- `hyla arena start`：複数エージェントを同じプロンプトで隔離 worktree の中で並列競走させる（[マルチエージェント・アリーナ & クロスレビュー](./arena.md) を参照）。
- `hyla universe start` は `hyla arena start` の別名（[並列宇宙プログラミング](./universe.md) を参照）。
- `hyla universe preview <id> [--cmd '…']`：各 worktree でフォアグラウンドのサーバーを動かし、各レーンのライブプレビューを並べたページを開く。`--cmd` を省くと起動コマンドを worktree から読む（`package.json`、`deno.json`、`Makefile`、Django、Cargo、Go、`index.html` だけの構成）。予約ポートは `PORT` と `HOST` で渡す。
- そのページの「Mirror scroll, clicks, typing and navigation from the first pane」は、スクロール比率、一意な `button`/`a[href]` のクリック、id・name・DOM パスで特定した同期対象のフォーム項目（フォーカスを含む）、そして各ペインの遷移（`pushState` も含む）を同期する。
- `hyla universe preview <id> --cmd '…' --pane` はプレビューページを Hyla のブラウザーペインで開く（`HYLA_PANE` があれば現在のペインの隣に split、なければ新しいセッション）。検証結果がまだなければアリーナの `--test` コマンドが自動実行され、`--test "<cmd>"` で明示指定もできる。
- メトリクスパネル：各レーンにテスト結果、メモリ（RSS）、レイテンシ、変更行数、コミット数を表示し、2 秒ごとに `/universe/metrics` から更新する。
- リクエスト比較：ページから同じリクエスト（`/universe/request`）を各レーンへ送り、ステータス・レイテンシ・本文を並べて表示し、応答が同一かどうかを示す。
- `Combine`：ページのフォーム（または `hyla universe combine <id> "…" [--agent …]`）が、エージェントにブランチ `arena/<id>/combine` で 4 つ目のバージョンを合成させ、新しい Hyla セッションとして開く。

## 2. Dream Mode（夢見モード）

**状態：一部実装**

あなたが眠っている間に、Hyla が解決する価値のある問題を自分で見つけます。Factory がユーザーから Issue を受け取るのに対し、Dream Mode は自らタスクを見つけ、隔離環境で作業し、朝のレポートを残します。

各モードの自主的な探索目標：

| モード | 探索目標 |
| --- | --- |
| Performance | 性能ボトルネックを見つけ、ベンチマークして最適化する |
| Quality | コードの欠陥と異常系を見つける |
| Testing | 不足しているテストを補い、フレーキーな失敗を探す |
| Architecture | より単純な設計を探る |
| Feature | プロジェクトの現状から新機能をプロトタイプする |
| Wild | 誰も思いつかなかった着想に挑戦する |

すべての実験は token・時間・リソースの予算を設定した隔離環境で行われ、既定ではマージも公開もしません。Hyla の縁のカエルは夜になると眠り、頭上に研究中の問いを浮かべます。

**実装済み**

- `hyla dream start [--at HH:MM] [--max-tokens N] [--max-cost-usd N] [--repo dir] [--agent claude] [--modes quality,testing] [--cmd check] [--max-minutes 45] [--max-parallel 1] [--max-output-kb 4096] [--max-repeat-errors 5] [--max-memory-mb N] [--max-cpu-percent N] [--dry-run] [--json]`
- `hyla dream ls`、`hyla dream report [id]`、`hyla dream stop <id>`。
- 6 つのモードすべてが利用可能。各タスクは Factory の worktree で実行され、自動マージはしない（[Dream Mode](./dream.md)、[ガードレール、却下してルール化 & 夜間ファクトリ](./factory.md) を参照）。
- 朝のレポート：`hyla dream report [id]` は `Found: N tasks · N candidates · N clean · N failed` とタスクごとの 1 行要約を先頭に表示し、続けて詳細を並べる。`--pane` はレポートをファイルに書き、Hyla のファイルペインで開く（現在のペインの隣に split、または新しいセッション）。
- `Review Dreams`：`hyla dream review [id] [--json] [--pane]` はタスクごとの状態、判定、変更ファイル、行数、コミット数、ブランチと review／replay コマンドを表示する。`--pane` はレビュー表をファイルペインで開く。
- 実験のリプレイ：`hyla dream replay <run> [task] [--agent …] [--prompt …]` は新しい worktree で実験を再実行し、元の実験の要約を表示するファイルペインを横に split で開く。
- カエルの睡眠アニメーション：Dream の実行中、カエルは目を閉じて呼吸しながら眠り、頭上の思考バブルに研究中の問いを表示する（`petme`、`proto.State.Dream`）。
- リソース上限：`--max-memory-mb N` と `--max-cpu-percent N` は、タスクのプロセスツリーが上限を超えたときにそのタスクを中断する。分数や出力上限と同じ扱い。

- 次のローカル時刻 23:00 に一度実行するには `hyla dream start --at 23:00 --max-tokens 80000 --max-cost-usd 2` を使います。デーモンを起動したままにしてください。`hyla dream stop <id>` で取り消せます。予算は Claude のタスクごとに適用されます。費用は Claude が制限します。入力、出力、キャッシュのトークンはメッセージ単位の報告で確認するため、最後の応答で超過する場合があります。「セッション → 夢のレビュー」で状態、ブランチ、使用量を確認し、再実行できます。

## 3. Agent Wormhole（マシン間の作業移行）

**状態：一部実装**

送信元で `hyla wormhole pack ../transfer --from <pane> --task "レビューを続ける"` を実行し、内容を確認して安全に転送します。HEAD の履歴、ステージ済み・未ステージの変更、無視されていない未追跡ファイル、タイムラインのターンを含みます。`--from` を省くと履歴の会話は含みません。信頼できる移行先で `hyla wormhole open ./transfer ./new-project` を実行し、必要なら `--agent claude` で新しいセッションを開始します。元のタスクは継続します。サブモジュールの作業ツリー、認証情報、実行中のプロセスは個別には移行しません。

**今後の構想**

あるマシンで動いているコーディングタスクを、別のマシンへドラッグして続けます：

```text
 MacBook Pro                Linux Server
┌──────────────┐           ┌──────────────┐
│  Claude Code │ ────────► │  Claude Code │
│  Project     │           │  Project     │
│  Context     │           │  Context     │
│  Changes     │           │  Changes     │
└──────────────┘           └──────────────┘
```

よくある場面：ノート PC の電池が切れそうなのでサーバーへ移す。Mac で書いて Windows で検証する。ローカルのリソースが足りないのでビルドとテストをリモートに任せる。会社から家に戻り、別の PC で同じタスクを続ける。最初の版では Git の状態・未コミットの変更・タスクの文脈・再開可能なセッション履歴を移し、移行先でエージェントを起動し直します。

Hyla にはすでに daemon、[Remote](./remote.md)、[Pocket](./pocket.md)、[BeaconTower](./beacontower.md)、[Sync](./sync.md) があり、この方向性とよく合っています。

## 4. Hyla Swarm（マルチエージェント・スウォーム）

**状態：実装済み**

Antigravity の `/swarm` スラッシュコマンドの仕組みを基盤に、**現在のペインの coding agent（`$HYLA_PANE`）をコーディネーター（`@coordinator`）**として、隣接ペインで複数の異なる役割・モデルの coding agent（`claude`、`codex`、`agy`、`opencode`、`pi`、`pigo`）を `#seq` 共有メッセージボード経由で協調させます（[Hyla Swarm](./swarm.md) を参照）。

**実装済み**

- `hyla swarm init [title…] [--goal text] [--role role]` で現在のペインを `@coordinator` として登録（べき等。最初の `add` でも自動初期化）。
- 独立した組み込み `/pane-swarm` skill（`~/.claude/skills/pane-swarm`、`~/.agents/skills/pane-swarm`）。`hyla skill setup` でインストール・自動同期され、`hyla skill show pane-swarm` で確認可能。
- `hyla swarm add <name> [--role …] [--agent …] [--model …] [--workspace inherit|worktree] [--base ref] [--fork member] [--files a,b] [--channels c1,c2] [--direction …] [--anchor …] [--count N | --tasks a,b] <brief…>` でペイン自動分割・独立ブリーフ作成・`HYLA_SWARM`/`HYLA_SWARM_MEMBER`/`HYLA_SWARM_ROLE` 注入・Path Claim 自動登録・git worktree 隔離・クロスエージェント fork ハンドオフを実現。
- `#seq`・`@mention`・`#channel` 対応のメッセージボード（`post`、`send`、`board`、ブロッキング型 `wait`）。
- 停滞検出（`unread_coordinator`、`unanswered_mention`、`exited_silent`、`all_idle`）。
- `hyla swarm overview [--open]` による Markdown 概要の file pane 表示と、`SessionStart` / `UserPromptSubmit` hook による差分注入。
- ヘルパー権限の制限と、`done` / `close` 時のコーディネーターペイン保護。

- 「セッション → Swarm ボード」で活動中のグループ、メンバーと最近の投稿を確認し、更新や投稿ができます。

## 優先度

下表は元のリストによる各アイデアの主観的な順位に現在の状態を併記したものです。難易度は最初の使える版の目安です。

| # | 機能 | 状態 | 目を引く度 | 実用性 | 実装難易度 |
| --- | --- | --- | :---: | :---: | :---: |
| 1 | 並列宇宙プログラミング | 一部実装 | ★★★★★ | ★★★★★ | 中 |
| 2 | 夢見モード | 一部実装 | ★★★★★ | ★★★★ | 中 |
| 3 | マシン間の作業移行 | 一部実装 | ★★★★ | ★★★★ | 高 |
| 4 | Hyla Swarm（マルチエージェント・スウォーム） | 実装済み | ★★★★★ | ★★★★★ | 中 |

> # Hyla 4.0 — Explore the possibilities.
>
> 昼は、あなたと AI がソフトウェアのいろいろな未来を探る。
> 夜は、AI がソフトウェアをより良くする可能性を探し続ける。

[Hyla スキル](./agents.md)は 4 つの作業手順を含み、それぞれ専用スキルもあるため `/universe`、`/dream`、`/wormhole`、`/pane-swarm` を単独で呼び出せます。`hyla skill show hyla` でインストール済みのガイドを確認できます。

### 次の一手

今後はアイドル検出、独自ビルドの自動化、ホスト間の直接転送に取り組みます。
