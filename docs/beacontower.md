---
title: Deploy a BeaconTower Relay Server
description: Host the end-to-end encrypted relay that connects your Hyla machines by pair code, then enable it on the host and add the code on the other machine.
---

# Deploy a BeaconTower Relay Server

[BeaconTower](./beacontower-design.md) is Hyla's self-hosted relay for reaching another machine by a pair code. The relay only forwards encrypted frames: each pair of machines keeps its own X25519 + PSK tunnel, and the server cannot read the traffic. One standalone binary, no database and no external dependencies.

This page covers the whole path: run the relay on a VPS, let the host machine listen through it, and add the pair code on the machine you connect from.

## 1. Run the relay on a VPS

### Install the binary

On Linux or macOS:

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
```

The script installs `beacontower` into `/usr/local/bin` as root, or into `~/.local/bin` for a normal user, and verifies the checksum. Windows builds are available as a `.zip` on the [releases page](https://github.com/smallnest/hyla/releases).

Or build it from source, with nothing else needed:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o beacontower ./cmd/beacontower
```

### Start it

The simplest deployment, on a bare VPS with no domain or certificate:

```sh
beacontower -listen :7474 -token your-relay-secret
```

`-token` is optional, but anyone who reaches an open relay can register a host and try to connect; set one unless you control the network. The address in Hyla is then `your-vps-ip:7474`, and the token is `your-relay-secret`.

Open port `7474` (or whatever you pass to `-listen`) in the VPS firewall and security group.

### Options

Every flag has an environment variable where noted:

| Flag | Environment | Default | What it does |
| --- | --- | --- | --- |
| `-listen` | `BEACONTOWER_LISTEN` | `:7474` | Address to listen on |
| `-token` | `BEACONTOWER_TOKEN` | empty (no auth) | Shared relay access token hosts and clients must present |
| `-tls-cert` / `-tls-key` | — | empty | Serve built-in TLS 1.3+; both must be set together |
| `-ws-path` | — | `/ws` | WebSocket upgrade path |
| `-max-hosts` | — | `1024` | Maximum hosts registered at once |
| `-max-sessions` | — | `4096` | Maximum concurrent bridged sessions |
| `-version` | — | — | Print the version and exit |

One port serves both the native binary protocol (`BT01`) and HTTP/WebSocket: `/ws` upgrades to WebSocket, and `/healthz` answers a health check.

### TLS

Point Hyla at the relay with `tls://` or `wss://` and the relay needs a certificate:

```sh
beacontower -listen :7474 -tls-cert fullchain.pem -tls-key privkey.pem -token your-relay-secret
```

Use `tls://relay.example.com:7474` or `wss://relay.example.com:7474/ws` in Hyla. TLS protects each hop to the relay; the end-to-end tunnel between the two machines stays encrypted either way.

### Behind Caddy or Nginx

To reuse port 443 and get through strict firewalls, listen on localhost and proxy the WebSocket path:

```sh
beacontower -listen 127.0.0.1:7474 -token your-relay-secret
```

Caddyfile:

```caddy
relay.example.com {
    reverse_proxy /ws 127.0.0.1:7474
}
```

Nginx needs HTTP/1.1 and the upgrade headers:

```nginx
location /ws {
    proxy_pass http://127.0.0.1:7474;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 1d;
}
```

The address in Hyla is `wss://relay.example.com/ws`.

### Run it as a service

On a Linux VPS with systemd, put the token in a root-only environment file and run the relay under its own user:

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
# /etc/beacontower.env, mode 0600
BEACONTOWER_TOKEN=your-relay-secret
```

```sh
sudo systemctl enable --now beacontower
```

## 2. Turn on the host

On the machine you want to reach, enable BeaconTower and point it at your relay:

```sh
hyla beacontower enable your-vps-ip:7474 --token your-relay-secret
```

This starts `hylad`'s `beacontower://` listener, using the configured relay, and generates this machine's key and pair code on first use. The same switches live in **Settings › Remote Connection › BeaconTower**: enter the relay address and token, then turn on **Provide BeaconTower Service**.

The relay address accepts `host:port`, `tls://host:port`, `ws://host:port/path` or `wss://host/path`. In the [configuration file](./configuration.md) the same settings are:

```ini
listen = beacontower://
beacontower-relay = your-vps-ip:7474
beacontower-token = your-relay-secret
```

The machine's key and PSK are kept in `~/.hyla/beacontower.json` with mode `0600`.

Print the pair code to paste on the other machine:

```sh
hyla beacontower status   # listener state, relay address and pair code
hyla beacontower code     # the pair code alone
hyla beacontower code --qr  # as a terminal QR code
```

The pair code looks like `beacontower://bt1_...`. It embeds the relay address, this machine's public key, the PSK and the relay token when one is set, so treat it like a password: anyone with it can reach this machine's sessions.

## 3. Add the host on the other machine

In the other Hyla, open **Settings › Remote Connection › BeaconTower** and paste the pair code, or add it from the sidebar's **+** menu under the BeaconTower entry. The machine appears as a remote host with its own sessions beside your local ones, like any [remote machine](./remote.md).

## Day to day

```sh
hyla beacontower relay <url> [--token <secret>]  # change the relay address or token (--clear-token removes it)
hyla beacontower disable                         # stop listening through BeaconTower
hyla beacontower enable                          # listen again with the current settings
hyla beacontower rotate                          # new key and PSK; old pair codes stop working
```

`hyla daemon serve --listen beacontower://` starts `hylad` with the listener directly. Changes to the relay address, token or rotate flag are picked up and restart the listener without restarting `hylad`.

## When something does not connect

- Check the relay is up: `curl http://your-vps-ip:7474/healthz`, and check its logs (`beacontower: listening on … (ws=/ws tls=… auth=true)`).
- Confirm the host and the connecting machine use the same relay URL and token. A mismatch shows as the host never coming online.
- Behind a proxy, make sure `/ws` upgrades to HTTP/1.1 WebSocket; the relay needs long-lived connections.
- TCP clients need port `7474` open; `wss://` inside a proxy only needs 443.
- If a pair code leaked or a machine was lost, run `hyla beacontower rotate` on the host and share the new code.

See [BeaconTower design](./beacontower-design.md) for the protocol and security details.
