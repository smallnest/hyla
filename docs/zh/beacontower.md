---
title: 部署 BeaconTower 中继服务器
description: 自建端到端加密中继服务器，让两台 Hyla 通过配对码连接：部署 relay、开启主机监听、在另一台机器上添加配对码。
---

# 部署 BeaconTower 中继服务器

[BeaconTower](./beacontower-design.md)（烽火台）是 Hyla 的自建加密中继：两台机器用配对码连上之后，只建立一条端到端加密隧道，中继只转发密文，读不到流量内容。服务端是单个二进制，不依赖数据库，也没有其他外部组件。

这一页讲完整流程：在 VPS 上跑起中继服务器，让被访问的主机通过它监听，再在另一台机器上添加配对码。

## 1. 在 VPS 上部署中继服务器

### 安装二进制

Linux 或 macOS：

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
```

脚本会校验 SHA-256，以 root 身份安装到 `/usr/local/bin`，普通用户则安装到 `~/.local/bin`。Windows 可从[发布页](https://github.com/smallnest/hyla/releases)下载 `.zip`。

也可以直接从源码编译，不依赖 GUI、`mygo` 或 `sqlite`：

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o beacontower ./cmd/beacontower
```

### 启动

最简部署，不需要域名和证书：

```sh
beacontower -listen :7474 -token your-relay-secret
```

`-token` 是可选中继访问令牌，但谁都能访问的开放中继有可能被其他人注册主机或尝试连接，建议设置。Hyla 里填写的中继地址就是 `your-vps-ip:7474`，令牌是 `your-relay-secret`。

记得在 VPS 防火墙和安全组放行 `7474` 端口（或你传给 `-listen` 的端口）。

### 命令行参数

| 参数 | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `-listen` | `BEACONTOWER_LISTEN` | `:7474` | 监听地址 |
| `-token` | `BEACONTOWER_TOKEN` | 空（不鉴权） | 可选的中继访问令牌，主机和客户端都要带上 |
| `-tls-cert` / `-tls-key` | — | 空 | 启用内置 TLS 1.3+，两个必须同时指定 |
| `-ws-path` | — | `/ws` | WebSocket 升级路径 |
| `-max-hosts` | — | `1024` | 最大同时在线主机数 |
| `-max-sessions` | — | `4096` | 最大并发桥接会话数 |
| `-version` | — | — | 打印版本并退出 |

同一个端口同时处理原生二进制协议（`BT01`）和 HTTP/WebSocket：`/ws` 升级为 WebSocket，`/healthz` 用于健康检查。

### 直连 TLS

Hyla 里填 `tls://` 或 `wss://` 时，中继需要证书：

```sh
beacontower -listen :7474 -tls-cert fullchain.pem -tls-key privkey.pem -token your-relay-secret
```

Hyla 中填 `tls://relay.example.com:7474` 或 `wss://relay.example.com:7474/ws`。TLS 保护的是到中继的每一跳；两台机器之间的隧道无论是否启用 TLS 都是端到端加密的。

### 放在 Caddy / Nginx 后面

复用 443 端口，绕过严苛防火墙：中继只监听本机，代理转发 WebSocket 路径：

```sh
beacontower -listen 127.0.0.1:7474 -token your-relay-secret
```

Caddyfile：

```caddy
relay.example.com {
    reverse_proxy /ws 127.0.0.1:7474
}
```

Nginx 需要 HTTP/1.1 和 Upgrade 头：

```nginx
location /ws {
    proxy_pass http://127.0.0.1:7474;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 1d;
}
```

Hyla 中填 `wss://relay.example.com/ws`。

### 作为系统服务运行

在装有 systemd 的 Linux VPS 上，把令牌放进仅 root 可读的环境文件，用独立用户运行：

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
# /etc/beacontower.env，权限 0600
BEACONTOWER_TOKEN=your-relay-secret
```

```sh
sudo systemctl enable --now beacontower
```

## 2. 在主机上开启服务

在被访问的机器上开启 BeaconTower，并指向你的中继：

```sh
hyla beacontower enable your-vps-ip:7474 --token your-relay-secret
```

这会启动 `hylad` 的 `beacontower://` 监听并绑定到配置的中继，第一次使用时生成这台机器的密钥与配对码。也可以在 **设置 › 远程连接 › BeaconTower** 中填写中继地址和令牌，再打开 **提供 BeaconTower 服务** 开关。

中继地址支持 `host:port`、`tls://host:port`、`ws://host:port/path`、`wss://host/path`。在[配置文件](./configuration.md)中对应：

```ini
listen = beacontower://
beacontower-relay = your-vps-ip:7474
beacontower-token = your-relay-secret
```

本机密钥与 PSK 保存在 `~/.hyla/beacontower.json`，权限 `0600`。

查看状态和配对码：

```sh
hyla beacontower status     # 监听状态、中继地址与本机配对码
hyla beacontower code       # 只打印配对码
hyla beacontower code --qr  # 输出终端二维码
```

配对码形如 `beacontower://bt1_...`，里面包含中继地址、本机公钥、PSK 以及设置后的中继令牌。请像密码一样保管：拿到它的设备可以访问这台机器的会话。

## 3. 在另一台机器上添加

在另一台 Hyla 中打开 **设置 › 远程连接 › BeaconTower**，粘贴配对码；或者从边栏的 **+** 菜单里选择 BeaconTower 并填入配对码。添加后，这台机器会像[远程机器](./remote.md)一样出现在边栏里，带着自己的会话。

## 日常维护

```sh
hyla beacontower relay <url> [--token <secret>]  # 修改中继地址或令牌（--clear-token 清除令牌）
hyla beacontower disable                         # 停止通过 BeaconTower 监听
hyla beacontower enable                          # 用当前配置重新开启监听
hyla beacontower rotate                          # 轮换密钥和 PSK，旧配对码立即失效
```

`hyla daemon serve --listen beacontower://` 可以直接以 BeaconTower 监听启动 `hylad`。修改中继地址、令牌或轮换配置会被自动感知，监听热重启，无需重启 `hylad`。

## 连不上时

- 确认中继进程在跑：`curl http://your-vps-ip:7474/healthz`，并查看日志（形如 `beacontower: listening on … (ws=/ws tls=… auth=true)`）。
- 确认主机和客户端使用相同的中继地址与令牌；不一致时主机会一直显示离线。
- 放在反向代理后面时，确认 `/ws` 能升级为 HTTP/1.1 WebSocket，中继需要长连接。
- 直连 TCP 需要放行 `7474`；放进反代的 `wss://` 只需要 443。
- 配对码泄露或设备丢失时，在主机上执行 `hyla beacontower rotate` 并把新配对码发给其他设备。

协议与安全细节见 [BeaconTower 设计文档](./beacontower-design.md)。
