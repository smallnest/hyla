---
title: Code Evolution（コードのダーウィン進化）
description: 最良のパッチを目指す最適化実験を実行します。複数エージェントによる並列提案、ドル予算による費用の上限、テスト・差分チェック・ファジングで挙動の同一性を守ります。
---

# Code Evolution（コードのダーウィン進化）

パッケージとベンチマークを選び、Hyla に伝えます：「挙動は変えずにできるだけ速く。予算 10 ドル、2 時間」。Hyla は継続的な進化実験を行います。各世代で複数のエージェントが候補パッチを提案し、計測し、性能が退行したものや挙動が変わったものを捨て、最良のパッチを次の世代へ引き継ぎます。勝ったパッチが自動で適用されることはありません。

## 使う場面

- **ホットパスの最適化**：ベンチマークとテストスイートがある関数やパッケージの性能を高める。
- **バイナリサイズの予算**：`--goal binary` でコンパイルされたパッケージテストバイナリのサイズを縮める。
- **堅牢性の確認**：`--fuzz` で各候補に fuzz ターゲットを実行し、テストでは見つからない挙動の変化を捕まえる。

## 1 世代の流れ

1. **提案**：各エージェント（`--agent` と `--agents` の各エージェント）は現在の最良パッチの一時的な clone で作業し、対象パッケージの非テスト `.go` ファイルだけを編集できます。すべてのエージェントは並列に提案します。
2. **チェック**：パッケージのテストが `-race` 付きで失敗する場合、`go test -json` の各結果がベースラインと異なる場合（欠落・追加・pass/fail/skip の変化）、または設定した fuzz ターゲットが失敗する場合、その候補は却下されます。
3. **計測**：トップレベルのベンチマークを 3 回サンプルし、最小の中央値を取ります。`--goal binary` ではパッケージテストバイナリをコンパイルしてそのサイズを測ります。
4. **選択と記録**：最良の候補が新しい最良になります。`report.json` に各世代の提案者・費用・中央値を記録し、`best.patch` に勝ったパッチを保存します。
5. **停止**：`--generations`、`--duration` に達したとき、または費用が `--budget` に達したときに止まります。

費用は Claude の出力の `total_cost_usd` があればそれを優先し、なければトークン数 × `--price`（100 万トークンあたりの米ドル）で見積もります。

## 目標

| 目標 | 指標 |
| --- | --- |
| `latency` | ベンチマークの中央値 ns/op |
| `bytes` | ベンチマークの中央値 B/op |
| `allocs` | ベンチマークの中央値 allocs/op |
| `binary` | コンパイルされたパッケージテストバイナリのサイズ |

## 使い方

```sh
hyla evolve ./internal/daemon \
  --bench BenchmarkDispatch \
  --goal latency \
  --budget 10 --price 3 \
  --agents 'claude -p;;codex exec' \
  --generations 5 --duration 2h \
  --fuzz FuzzEncode --fuzztime 10s \
  --out evolve-out
```

| フラグ | 意味 |
| --- | --- |
| `--bench Name` | 計測するトップレベルのベンチマーク（`--goal binary` では不要）。 |
| `--goal latency\|bytes\|allocs\|binary` | 最小化する指標。 |
| `--budget usd`、`--price usd` | 推定費用が予算に達したら停止。price はトークンを米ドルに換算。 |
| `--agents 'a;;b'` | 各世代の追加提案者を `;;` で区切って指定。引数を含められます。 |
| `--generations N`、`--duration d` | 停止条件。 |
| `--fuzz Name`、`--fuzztime d` | 各候補に指定の `Fuzz*` ターゲットを実行。 |
| `--agent '…'` | 最初の提案者コマンド。 |
| `--out dir` | `report.json` と `best.patch` を書き出すディレクトリ。 |
| `--json` | 機械可読なレポートを標準出力へ。 |

## 例

```sh
$ hyla evolve ./internal/daemon --bench BenchmarkDispatch --goal latency \
    --budget 5 --price 3 --agents 'codex exec' --generations 4 --out evolve-out
Testing BenchmarkDispatch at HEAD (uncommitted changes excluded)
0  baseline   1250 ns/op
1  improved   986 ns/op  (agent 2)  $0.42
2  improved   751 ns/op  (agent 2)  $0.31
3  unchanged  751 ns/op  (agent 1)  $0.18
4  improved   612 ns/op  (agent 2)  $0.35
Results: evolve-out
Best generation 4 saved as best.patch
Budget: $1.26 / $5.00 (generations)
```

`agent 1` は `--agent` の提案者、`agent 2` は `--agents` の最初の提案者です。各行には判定（`baseline`、`improved`、`unchanged`）、中央値、その回で勝った提案者、その回の費用が表示されます。
