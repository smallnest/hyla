---
title: BeaconTower リレーサーバーをデプロイする
description: 端末間の暗号化リレーを自分で立て、ホストで待ち受けを有効にし、もう一台にペアコードを追加します。
---

# BeaconTower リレーサーバーをデプロイする

[BeaconTower](./beacontower-design.md) は、ペアコードで別のマシンに繋ぐための Hyla の自前リレーです。リレーが転送するのは暗号化されたフレームだけで、二台の間には X25519 + PSK のトンネルがあります。サーバー側から中身は読めません。単体のバイナリひとつで動き、データベースも外部依存もありません。

このページでは、VPS でリレーを動かし、ホスト側でリレー経由の待ち受けを有効にし、もう一台にペアコードを追加するところまでを扱います。

## 1. VPS でリレーを動かす

### バイナリを入れます

Linux または macOS で:

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
```

スクリプトは SHA-256 を検証してから、root なら `/usr/local/bin` に、一般ユーザーなら `~/.local/bin` に `beacontower` を入れます。Windows 向けは[リリースページ](https://github.com/smallnest/hyla/releases)の `.zip` です。

ソースからもビルドできます:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o beacontower ./cmd/beacontower
```

### 起動します

ドメインも証明書も要らない、いちばん簡単な形:

```sh
beacontower -listen :7474 -token your-relay-secret
```

`-token` は任意ですが、誰でも届くリレーでは他人がホスト登録や接続を試せます。ネットワークを自分で管理している場合を除き、設定してください。Hyla にはリレー先として `your-vps-ip:7474`、トークンに `your-relay-secret` を入れます。

VPS のファイアウォールとセキュリティグループで `7474`（または `-listen` に渡したポート）を開けてください。

### オプション

| フラグ | 環境変数 | 既定値 | 説明 |
| --- | --- | --- | --- |
| `-listen` | `BEACONTOWER_LISTEN` | `:7474` | 待ち受けるアドレス |
| `-token` | `BEACONTOWER_TOKEN` | 空（認証なし） | ホストとクライアントが示す共有アクセストークン |
| `-tls-cert` / `-tls-key` | — | 空 | 組み込みの TLS 1.3+ を有効にする。両方必要 |
| `-ws-path` | — | `/ws` | WebSocket へアップグレードするパス |
| `-max-hosts` | — | `1024` | 同時に登録できるホスト数 |
| `-max-sessions` | — | `4096` | 同時にブリッジするセッション数 |
| `-version` | — | — | バージョンを表示して終了 |

同じポートがバイナリプロトコル（`BT01`）と HTTP/WebSocket の両方を扱います。`/ws` が WebSocket に上がり、`/healthz` がヘルスチェックに応えます。

### TLS

Hyla で `tls://` か `wss://` を使うときは証明書が必要です:

```sh
beacontower -listen :7474 -tls-cert fullchain.pem -tls-key privkey.pem -token your-relay-secret
```

Hyla には `tls://relay.example.com:7474` か `wss://relay.example.com:7474/ws` を入れます。TLS が守るのはリレーまでの各区間で、二台の間のトンネルはどちらでも端末間で暗号化されています。

### Caddy / Nginx の後ろに置く

443 番を共有し、厳しいファイアウォールを通すには、ローカルにだけ待ち受けて WebSocket のパスを転送します:

```sh
beacontower -listen 127.0.0.1:7474 -token your-relay-secret
```

Caddyfile:

```caddy
relay.example.com {
    reverse_proxy /ws 127.0.0.1:7474
}
```

Nginx は HTTP/1.1 と Upgrade ヘッダが要ります:

```nginx
location /ws {
    proxy_pass http://127.0.0.1:7474;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 1d;
}
```

Hyla には `wss://relay.example.com/ws` を入れます。

### サービスとして動かす

systemd のある Linux VPS では、トークンを root だけ読める環境ファイルに置き、専用ユーザーで動かします:

```ini
# /etc/systemd/system/beacontower.service
[Unit]
Description=BeaconTower relay
After=network-online.target
Wants=network-online.target

[Service]
User=beacontower
EnvironmentFile=/etc/beacontower.env
ExecStart=/usr/local/bin/beacontower -listen :7474
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

```sh
# /etc/beacontower.env、モード 0600
BEACONTOWER_TOKEN=your-relay-secret
```

```sh
sudo systemctl enable --now beacontower
```

## 2. ホスト側で待ち受けを有効にする

繋がれたいマシンで BeaconTower を有効にし、自分のリレーを指します:

```sh
hyla beacontower enable your-vps-ip:7474 --token your-relay-secret
```

`hylad` の `beacontower://` 待ち受けが設定済みのリレーで始まり、初回にこのマシンの鍵とペアコードが作られます。**設定 › リモート接続 › BeaconTower** でリレーアドレスとトークンを入れ、**BeaconTower サービスを提供** をオンにしても同じです。

リレーアドレスは `host:port`、`tls://host:port`、`ws://host:port/path`、`wss://host/path` を受け付けます。[設定ファイル](./configuration.md)ではこうです:

```ini
listen = beacontower://
beacontower-relay = your-vps-ip:7474
beacontower-token = your-relay-secret
```

このマシンの鍵と PSK は `~/.hyla/beacontower.json` にモード `0600` で保存されます。

もう一台に貼るペアコードを出します:

```sh
hyla beacontower status     # 待ち受けの状態、リレー先、このマシンのペアコード
hyla beacontower code       # ペアコードだけ
hyla beacontower code --qr  # 端末に QR コードとして表示
```

ペアコードは `beacontower://bt1_...` の形で、リレーアドレス、このマシンの公開鍵、PSK、設定されていればリレーのトークンを含みます。パスワードと同じように扱ってください。持っている誰でもこのマシンのセッションに届きます。

## 3. もう一台にホストを追加する

もう一台の Hyla で **設定 › リモート接続 › BeaconTower** を開き、ペアコードを貼るか、サイドバーの **+** メニューの BeaconTower の項目から追加します。追加したマシンは、ほかの[リモートマシン](./remote.md)と同じように、自分のセッションを連れてサイドバーに並びます。

## 日常の操作

```sh
hyla beacontower relay <url> [--token <secret>]  # リレー先やトークンを変える（--clear-token で削除）
hyla beacontower disable                         # BeaconTower での待ち受けを止める
hyla beacontower enable                          # 現在の設定で待ち受けを再開する
hyla beacontower rotate                          # 鍵と PSK を作り直す。古いペアコードは使えなくなる
```

`hyla daemon serve --listen beacontower://` はそのまま `hylad` を BeaconTower の待ち受け付きで起動します。リレー先、トークン、rotate の変更は検知され、`hylad` を再起動せずに待ち受けが再起動します。

## 繋がらないとき

- リレーが動いているか確かめます: `curl http://your-vps-ip:7474/healthz` とログ（`beacontower: listening on … (ws=/ws tls=… auth=true)` の形）。
- ホストと接続側でリレー URL とトークンが同じか確かめます。食い違うとホストはオンラインになりません。
- プロキシの後ろでは、`/ws` が HTTP/1.1 WebSocket に上がれるか確かめます。リレーは長時間の接続を必要とします。
- TCP の直結は `7474` を開ける必要があり、プロキシ内の `wss://` は 443 だけで足ります。
- ペアコードが漏れたりマシンを失ったら、ホストで `hyla beacontower rotate` を実行し、新しいコードを配ります。

プロトコルとセキュリティの詳細は [BeaconTower 設計](./beacontower-design.md) を参照してください。
