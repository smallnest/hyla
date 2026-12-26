---
title: Parallel Universe 平行宇宙编程
description: 让多个 Agent 在同一 prompt 上并行工作，横向对比实时指标与后端响应，并把各 lane 中最好的部分合成第四个版本。
---

# Parallel Universe 平行宇宙编程

写一次，探索所有可能。

Parallel Universe 把同一个 prompt 同时交给多个 Agent。每个 Agent 在自己的分支和 worktree 中工作，Hyla 把结果并排呈现：前端可以并排预览，后端可以对比同一个请求的响应。当你看清想保留哪些部分时，`Combine` 会启动第四个 Agent，把它们合成一个新版本。

## 适用场景

- **设计选型**：用一个 prompt 对比三种完全不同的首页布局。
- **后端行为对比**：把同一个请求发给几个实现，对比状态码、延迟和响应体。
- **无风险的实验**：每个 lane 都有独立的 worktree，在你选定之前不会合并任何东西。

## 工作原理

每个 lane 都是一个独立 worktree 中的 Agent 会话（分支 `arena/<id>/<agent>`）。`hyla universe preview` 打开的页面可以在各 lane 之间同步滚动、点击、输入和跳转，页面上还提供：

- **指标面板**：每个 lane 显示测试结果、内存（RSS）、延迟、改动行数和提交数，每两秒从 `/universe/metrics` 刷新。
- **请求对比**：填写请求方法和路径（可带 body），Hyla 把请求发给每个 lane，并排显示状态码、延迟和响应体，并标出所有 lane 响应是否一致。
- **Combine**：写下你想从每个 lane 取什么，Hyla 启动一个 Agent，读取各 lane 的 worktree，在新的 Hyla 会话里创建分支 `arena/<id>/combine`。

设置了 `HYLA_PANE` 时，`--pane` 会在当前 pane 旁 split 出浏览器 pane 打开预览页；否则在新会话中打开。

## 使用方法

```sh
# 让三个 Agent 在同一 prompt 上竞速，并带检查命令
hyla arena start --agents claude,codex,opencode --test "go test ./..." \
  "重新设计首页，给我三个完全不同的方案"

# --cmd 指定每个 lane 的启动命令，{port} 会按 lane 替换；不传时 Hyla 从 worktree
# 里读启动命令（package.json、deno.json、Makefile、Django、Cargo、Go，或只有一个
# index.html），并用 PORT 与 HOST 把端口交给它。
# 若各 lane 尚无检查结果，会自动执行 arena 的 --test 命令；也可用 --test "<cmd>" 显式指定。
hyla universe preview <arena-id> --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --pane

# 把你想要的部分合成第四个版本
hyla universe combine <arena-id> "A 的导航栏、B 的布局、C 的配色"
```

在预览页中：

1. 勾选 **Mirror scroll, clicks, typing and navigation from the first pane**，在其余 lane 里重复第一个 lane 的操作、输入与跳转。密码、隐藏和文件输入框不参与同步。可用 `data-hyla-sync="off"` 排除指定字段或表单。跳转会携带查询参数和片段，请仅对可信的 lane 使用测试数据。
2. 对比每个 lane 卡片里的 **Tests**、**Memory**、**Latency**、**Changes** 和 **Commits**。
3. 对比后端时，在 **Request** 中填写方法和路径（以及可选的 body），点击 **Send**。
4. 在 **Combine** 中写下从每个 lane 取什么，点击 **Combine**，Hyla 会输出新的会话、pane、分支和 worktree。

## 示例

```text
$ hyla arena start --agents claude,codex --test "go test ./..." "给登录接口加限流"
arena 3f2a91c0  status: running

$ hyla universe preview 3f2a91c0 --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --test "go test ./..." --pane
tests: 2 lanes passed
preview: http://127.0.0.1:49213/  (browser pane pane 9c4e1b2)
```

各 lane 开始提供服务后，请求对比会显示：

```text
GET /api/health                          所有 lane 响应一致
claude  200   3 ms   {"ok":true}
codex   200   6 ms   {"ok":true}
```

然后 `Combine` 会创建新的会话：

```text
combine session wf7b1c2d  pane 4d8f0a1  branch arena/3f2a91c0/combine
```
