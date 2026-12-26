---
title: 远程机器
description: 在 SSH 主机、WSL 发行版、Kubernetes Pod 或另一台 Hyla 上跑会话，并让它们出现在同一个边栏里。
---

# 远程机器

会话可以跑在另一台机器上，同时留在这个窗口的边栏里，和本机的会话并排。每台机器跑自己的 **hylad**，合上笔记本也不影响它的工作。

![边栏里的 SSH 主机：上面是本机会话，下面是各台机器上的会话](./images/remote-hosts-zh.jpg)

*每台机器在边栏里有自己的一组，下面是跑在它上面的会话。*

## 添加一台机器

在边栏的 **+** 菜单里选择 **Add SSH Host…**（添加 SSH 主机）：可以填 SSH 主机、WSL 发行版或另一台 Hyla；宿主机是 Pod 时选 **Add K8s Pod…**。

| 类型        | 地址                                            |
| ----------- | ----------------------------------------------- |
| SSH         | `me@devbox`，或 `ssh://me@devbox:2222`          |
| WSL         | `wsl://Ubuntu`                                  |
| 另一台 Hyla | `beacontower://` 配对码（自建高速加密中继）或 `tailcat://` 加上它的[配对码](./remote.md#tailcat) |
| K8s Pod     | Pod 的命名空间与名字                            |

那台机器上需要装 Hyla；如果没装，或者版本比你的旧，应用会通过连接替你安装或更新。主机由应用自己保存，[配置文件](./configuration.md#hosts)里没有 `host` 这一项；`hyla p2p` 与 `hyla pocket` 讲的是别人连到这台机器，而不是连到别的机器。

## 边栏里

每台机器的会话都列在本机会话旁边，标出所在主机和你给它的颜色。需要你的会话，不管跑在哪里都一样醒目。文件、窗格和 [CLI](./cli.md) 都和本机一样：在那台机器上跑 `hyla`，就在那台机器上开会话。

## 连接断了

笔记本休眠或网络断了，主机显示为未连接，而不是丢掉会话；**Reconnect Host** 把它们接回来，**Disconnect Host** 让它们继续在那边跑。主机的 `hylad` 可以从应用里重启；主机的 Hyla 比你的旧时，应用会提示，更新就在菜单里。

主机上的程序能不能驱动这个应用，取决于你有没有允许：**设置 › 智能体** 里有开关，主机的 `remote-control` 键是同一个意思。

<a id="remote-desktop"></a>
## 远程桌面

已连上的 BeaconTower 主机，在边栏菜单和它的设置页里都有 **远程桌面**。打开后，在浏览器窗格里实时看到主机的屏幕：本机的鼠标、键盘和剪贴板都可以操作主机，在主机上复制的文字也会进入本机剪贴板。

视图里有 **Fit**（适应窗口）和 **Full**（全屏），有 **Paste** 把本机剪贴板发送到主机，还有 **Reconnect**（重连）。工具栏的箭头可以把它收缩为只显示状态点和机器名，再点箭头或双击工具栏展开。按住工具栏可以拖动，避免挡住后面的桌面。主机有多块显示器时，可以用菜单选择显示哪一块。手机尺寸的窗口会在屏幕下方显示 **Keyboard**、**Esc**、**Tab** 和 **R-Click** 按钮。

画面以 H.264 经 BeaconTower 隧道传输；浏览器不能解码 H.264 时改用 JPEG。和主机的会话一样，这条流是端到端加密的。

### 主机需要什么

另一端的 Mac 要抓取屏幕并注入输入，因此需要 **系统设置 › 隐私与安全性** 里的两项权限：

- **屏幕录制**，用于画面。没有它，视图会显示提示条说明缺的是哪一项，并且收不到任何画面。
- **辅助功能**，用于鼠标和键盘。没有它，视图只能看不能操作，提示条会说明这一点。

主机上的 Hyla 必须在运行；macOS 只会为运行 `hylad` 的那个应用请求一次这两项权限。

远程桌面要求主机是 macOS。Windows 或 Linux 主机不会出现这一项。

设置 › 远程连接 › BeaconTower 里有一个 **允许远程桌面** 开关。关闭后，主机拒绝远程桌面连接，Pocket 也不再提供桌面入口；默认开启。配置项 `remote-desktop` 控制同一个开关。

### 在 Hyla Pocket 里

用 Tailcat 配对码或地址加密码连到这台机器的手机，可以在同一个监听上打开 `/pocket/desktop`：同一个视图，在手机浏览器里，用的是这台机器上的同一套权限。HylaPocket 从 `/pocket/api/hello` 的 `desktop` 字段知道这个路径存在。

浏览器直接打开的是 `tcp://` 监听：`http://<address>:<port>/pocket/desktop?token=<监听密码>`。监听方从第一个请求中取走密码，因此查看器自己的连接不会携带它。Tailcat 配对码已经允许了连接，那里的查看器也不需要 token。

## Tailcat

[Tailcat](https://github.com/smallnest/tailcat) 不需要账号、也不用装 Tailscale 就能连起两台机器：监听方给出一个**配对码**，你在另一台机器上贴上，两者通过中继找到彼此。找到之后，网络允许时数据直接在两者之间走，不允许时才经过中继。

Hyla 只在你要求时监听：在配置文件里写 `listen = tailcat://:7473`，或者在**设置 › 远程连接**里打开监听。默认关闭。

## BeaconTower（烽火台）

BeaconTower（`cmd/beacontower`）是针对公网 Tailcat/DERP 中继延迟高问题的自建零信任端到端加密（E2EE）中继方案。客户端与每台远端主机只建立一条 X25519 + PSK + ChaCha20-Poly1305 加密隧道并在隧道内多路复用，控制连接与各个终端窗格共享同一条隧道，无需反复握手。

在任意 VPS 上一键安装并启动单文件中继服务：

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
beacontower -listen :7474 -token your-relay-secret
```

随后在 **设置 › 远程连接 › BeaconTower** 中填入中继地址（支持 `your-vps:7474`、`tls://relay.example.com:7474` 或 `wss://relay.example.com/ws`）及可选令牌，开启服务后复制生成的 `beacontower://bt1_…` 配对码给其他设备即可（或执行 `hyla beacontower enable your-vps:7474 --token your-relay-secret`）。完整部署步骤见[部署 BeaconTower 中继服务器](./beacontower.md)，协议细节见 [BeaconTower 设计文档](./beacontower-design.md)。
