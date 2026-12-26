---
title: ペイン間の連携
description: Hyla で複数のペインや異なるエージェントが文脈を共有・引き継ぎ・協調するための 5 つの方法。
---

# ペイン間の連携

1 つのセッション内で複数のペインを開き、左で Claude Code が設計し右で Codex が実装するといった並列作業を行うとき、各ペインの会話とプロセスは既定では互いに分離されています。会話ログを無条件に流し込むとコンテキスト汚染やトークン浪費につながるため、Hyla では**必要な場面に応じて選べる 5 つの協調手段**を用意しています。

| 連携方法 | 向いている用途 | 異種モデル対応 | ショートカット | CLI |
| --- | --- | --- | --- | --- |
| **1. エージェント引き継ぎ (Handoff)** | 直近ターン・Git 状態・方針を別のエージェントへ渡す | 対応 | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd> | `hyla handoff` |
| **2. 共有コンテキストボード** | 同一セッション内のペイン間で仕様や決定事項を共有する | 対応 | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd>（情報ビュー） | `hyla context` |
| **3. セッション分岐 (Fork)** | 同じエージェントの会話履歴そのまま別ルートを試す | 同一エージェント | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd> | — |
| **4. クロスレビュー** | 別のエージェントに差分を読み取り専用で厳しく監査させる | 対応 | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>R</kbd> | `hyla review` |
| **5. CLI 連携とパス占有 (Claims)** | 他ペインの起動・出力読取・競合ファイルのロック | 対応 | — | `hyla read` / `prompt` / `claim` |
| **6. Hyla Swarm** | コーディネーターエージェントが `#seq` ボードで役割分担したワーカーを複数ペインに率いる | 対応 | — | `hyla swarm` · [ドキュメント](./swarm.md) |

---

## 1. クロスエージェント引き継ぎ（`hyla handoff`）

調査や設計を終えたペインから、別のエージェント（またはすでに開いている隣のペイン）へ作業を引き継ぐときに使います。長いテキストを端末に直接貼り付けて崩れる心配はありません。

![Hyla の引き継ぎダイアログ](./images/pane-handoff.jpg)

***ペイン › 別のエージェントへ引き継ぎ…** で概要ファイルを生成し、新規分割ペインまたは既存ペインへ引き継ぎます。*

1. <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd>（Windows/Linux は <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd>）または **ペイン › 別のエージェントへ引き継ぎ…** を選びます。
2. Hyla が元ペインの直近ターン（指示・ツール実行・結論）、Git ブランチや変更ファイル、共有コンテキストの内容を抽出し、簡潔な Markdown ブリーフをファイルに書き出します。
3. 新しく分割した異種エージェント（Claude Code、Codex、`agy`、OpenCode、Pi）または既存の別ペインへ、そのファイルパスを読むよう短い指示を送ります。

```sh
hyla handoff --to codex "設計に沿って認証ハンドラとテストを実装して"
hyla handoff --to-pane <pane-id> "上記の引き継ぎファイルを読んで手順 2 を続行"
```

---

## 2. 共有コンテキストボード（`hyla context`）

同じセッション内でバックエンド・フロントエンド・テストなどを並列進行するとき、全履歴ではなく「決定した仕様や注意点」だけを共有します。

![情報サイドパネルの共有コンテキストカード](./images/pane-context-board.jpg)

***情報** サイドパネル（<kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd>）の **共有コンテキスト** カードから、共有エントリの追加・削除や **自動同期** の切り替えができます。*

- **差分だけの増分注入**：`hyla skill setup` 導入済みなら、新しく開始されたエージェントには `SessionStart` 時に共有ボードが渡され、動作中の Claude Code ペインには他のペインが更新した未読エントリだけが `UserPromptSubmit` で注入されます。変更がなければ追加トークンは 0 です。
- **ターン完了時の自動サマリー**：**自動同期**（`hyla context auto on`）を有効にすると、エージェントがターンを完了（`working → idle`）するたびに最新結論と変更ファイルを `auto:<pane>` スロットへ自動要約します。

```sh
hyla context set api-contract "POST /v1/login は {token, expiresAt} を返す" --files internal/auth/login.go
hyla context note "SQLite を WAL モードへ切り替え済み"
hyla context ls
hyla context auto on
```

---

## 3. エージェントセッションの分岐（Fork）

同じモデルの会話文脈を 100% 保ったまま別案を試したいときは、**ペイン › エージェントセッションを分岐**（<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd>）を使います。`claude --fork-session` や `codex fork`、`pi --fork`、OpenCode `session.fork`、`agy` `/fork` を用いて隣に新しい分割ペインを開きます。

---

## 4. クロスレビュー（Cross-Review）

書いた本人にそのままレビューさせず、あえて別のエージェントに監査させる場合は **ペイン › 別のエージェントでクロスレビュー**（<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd>、または `hyla review`）を実行します。詳細は[マルチエージェントアリーナ・クロスレビュー](./arena.md)を参照してください。

---

## 5. CLI 操作とパスロック（`hyla claim`）

すべてのペインには `$HYLA_SESSION` と `$HYLA_PANE` が設定されます。`hyla skill setup` 後、エージェントは他ペインの出力読取・指示送信・ファイル編集ロックを直接行えます。

![左右分割ペインで handoff と context を扱う例](./images/pane-split-collab.jpg)

*同一セッションの左右ペインで `hyla handoff` と `hyla context ls`、`hyla claim ls` を確認している画面。*

```sh
pane=$(hyla split --down -- go test ./...)
hyla wait "$pane" --exit || hyla read "$pane" -n 80
hyla claim add "internal/auth/*" --mode block --reason "Migrating auth tokens" --ttl 1800
```
