---
title: Remote Machines
description: Run sessions on an SSH host, a WSL distro, a Kubernetes pod or another Hyla, and see them in the same sidebar.
---

# Remote Machines

A session can run on another machine and still sit in this window's sidebar, beside the ones on this computer. Each machine runs its own **hylad**, so closing your laptop does not stop its work.

![The sidebar's SSH hosts: this machine's sessions above, the machines' sessions below](./images/remote-hosts-en.jpg)

*Each machine has its own group in the sidebar, with the sessions that run on it.*

## Add a machine

In the sidebar's **+** menu choose **Add SSH Host…** for an SSH host, a WSL distro or another Hyla, or **Add K8s Pod…** for a pod:

| Kind        | Address                                        |
| ----------- | ---------------------------------------------- |
| SSH         | `me@devbox`, or `ssh://me@devbox:2222`         |
| WSL         | `wsl://Ubuntu`                                 |
| Another Hyla | `beacontower://` pair code (self-hosted fast E2EE relay) or `tailcat://` + [pair code](./remote.md#tailcat) |
| K8s pod     | the pod's namespace and name                   |

Hyla needs to be installed on the machine; if it is missing, or older than yours, the app offers to install or update it over the connection. The app keeps the hosts itself: there is no `host` key in the [configuration file](./configuration.md#hosts), and `hyla p2p` and `hyla pocket` are about other machines reaching this one, not about reaching them.

## In the sidebar

Each machine's sessions are listed beside your own, marked with the host they run on and the colour you gave it. A session that needs you stands out the same way, wherever it runs. Files, panes and the [CLI](./cli.md) work as on this machine: `hyla` there starts a session there.

## When it drops

A sleeping laptop or a lost link shows the host as disconnected rather than losing its sessions; **Reconnect Host** brings them back. **Disconnect Host** leaves them running on the machine. The host's `hylad` can be restarted from the app, and a host whose Hyla is older than yours says so, with the update a menu item away.

A host's programs can drive this app only when it is allowed: **Settings › Agents** has the switch, and the host's `remote-control` key is the same one.

## Remote Desktop

A BeaconTower host that is connected shows **Remote Desktop** in its sidebar menu and on its Settings page. The item opens a live view of the host's screen in a browser pane: the mouse, the keyboard and the clipboard of this computer drive the host, and a text copied on the host reaches this computer's clipboard.

The view has **Fit** and **Full** for the size of the screen, **Paste** to send this computer's clipboard to the host, and **Reconnect**. The toolbar's arrow folds it to its status dot and the machine's name; the arrow or a double-click on the toolbar shows it again. Drag the toolbar to move it off what is behind it. When the host has more than one display, a menu chooses the one it shows. A phone-like window gets **Keyboard**, **Esc**, **Tab** and **R-Click** buttons under the screen.

The screen sends H.264 through the BeaconTower tunnel, and JPEG when the browser cannot decode H.264. The stream is encrypted end to end, as the host's sessions are.

### What the host needs

The Mac at the other end captures its screen and injects input, so it needs two permissions in **System Settings › Privacy & Security**:

- **Screen Recording**, for the screen. Without it the view shows a banner that names it, and no picture arrives.
- **Accessibility**, for the mouse and the keyboard. Without it the view is read only, and a banner says so.

The host's Hyla must be running, and macOS asks for these permissions once for the app that runs `hylad`.

Remote Desktop needs macOS on the host. A host on Windows or Linux shows no such item.

Settings › Remote Connection › BeaconTower has an **Allow Remote Desktop** switch. When it is off, the host refuses remote desktop streams and Pocket does not advertise the desktop; it is on by default. The `remote-desktop` configuration key sets the same switch.

### In Hyla Pocket

A phone that connects to this machine with a Tailcat pair code or an address and a password can open `/pocket/desktop` on the same listener: the same view, in the phone's browser, with the same permissions on this machine. HylaPocket reads `desktop` from `/pocket/api/hello` to know that the path is there.

A `tcp://` listener is the one a browser opens: `http://<address>:<port>/pocket/desktop?token=<the listener's password>`. The listener takes the password from the first request, so the viewer's own connection does not carry it. A Tailcat pair code admits the connection already, and the viewer there needs no token either.

## Tailcat

[Tailcat](https://github.com/smallnest/tailcat) connects two machines without an account and without installing Tailscale: the listener shows a **pair code**, you paste it into the other machine, and the two find each other through a relay. Once they do, the data goes directly between them when the network allows it, and through the relay when it does not.

Hyla listens only when you ask it to: `listen = tailcat://:7473` in the configuration file, or the listener in **Settings › Remote Connection**. It is off by default.

## BeaconTower

BeaconTower (`cmd/beacontower`) is Hyla's fast, zero-trust end-to-end encrypted relay alternative to public DERP/Tailcat relays. Each client keeps a single X25519 + PSK + ChaCha20-Poly1305 encrypted tunnel with built-in stream multiplexing so control RPCs and terminal panes open over the same session without repeating full handshakes.

Install or run the standalone relay on any VPS:

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
beacontower -listen :7474 -token your-relay-secret
```

Then configure your relay endpoint (for example `your-vps:7474`, `tls://relay.example.com:7474`, or `wss://relay.example.com/ws`) under **Settings › Remote Connection › BeaconTower** or via `hyla beacontower enable your-vps:7474 --token your-relay-secret`. See [Deploy a BeaconTower Relay Server](./beacontower.md) for the full setup and [BeaconTower Design](./beacontower-design.md) for the protocol specification.
