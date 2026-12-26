---
title: ガードレール、却下してルール化 & 夜間ファクトリ
description: パス占有宣言、衝突レーダー、却下してルール化、Web ゲーム、夜間自律ファクトリで安全に並列運用します。
---

# ガードレール、却下してルール化 & 夜間ファクトリ

Hyla は複数のコーディングエージェントを同時かつ自律的に動かすための 4 つの安全・自動化機能を備えています。

## 1. クロスペインパスの占有宣言 & 衝突レーダー (`#20`)

特定ファイルやグロブパターンをペインに割り当て、マージ前に使い捨てワークツリーで統合テストを事前検証します：

```sh
hyla claim add "internal/auth/*" --mode block --reason "Migrating auth tokens" --ttl 1800
hyla claim ls
hyla claim release <claim-id>

hyla clash check --base main --branches feat/a,feat/b --cmd "go test ./..."
```

## 2. 却下してルール化 (`#23`)

- **却下してルール化**: **Changes** パネルのコード差分ハンクで **却下してルール化** を押すと、差分を戻して `AGENTS.md` または `.hyla/rules.md` に恒久ルールを追記します。

```sh
hyla rule add "生 SQL 文字列連結を禁止する" --file internal/db/query.go --dest agents
```

## 3. 夜間自律ファクトリ・暴走遮断・Feishu 朝レポート (`#24`)

```sh
hyla factory start --issues 17,20,23 --agent claude --max-parallel 2 --max-minutes 45 --cmd "go test ./..." --auto-enqueue --feishu-chat <chat-id>
hyla factory status <run-id>
hyla factory digest <run-id> --feishu-chat <chat-id>
hyla factory stop <run-id>
```

Factory と [Dream Mode](./dream.md) ではタスクごとに `--max-memory-mb 2048 --max-cpu-percent 300` を設定できます。互換性のある `ps` が必要です。RSS が 1 回、CPU が連続 4 回上限を超えた場合や計測に失敗した場合にタスクを停止します。

## 4. Web ゲームペイン (`#17`)

**`hyla.webgames`** プラグインでは 2048、スネーク、テトリス、ブロック崩し、マインスイーパー、カスタム URL をプレイでき、エージェントが作業完了または確認待ちになると自動一時停止します。
