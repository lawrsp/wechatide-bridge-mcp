---
description: "Use when you are on a client machine and need the native WeChat DevTools CLI (cli.bat on Windows, cli elsewhere) through the wechatide-bridge MCP server: opening or reopening the automation port for miniprogram-automator, and running selected DevTools CLI commands (auto, open, close, login, preview, upload, quit) on the bridge host."
---

# 微信开发者工具 CLI（通过 wechatide-bridge）

> 你在客户端；`wechatide-bridge` 在宿主机。本文档只描述 bridge 的 `cli` 工具，`wechatide` 是另一个 CLI，见 `../wechatide/SKILL.md`。

## 何时使用

- 你在客户端跑 `miniprogram-automator`，微信开发者工具在 bridge 宿主机上。
- 需要打开、复用或重新打开开发者工具的自动化端口。
- 需要通过 bridge 在宿主机执行 `open`、`close`、`login`、`preview`、`upload`、`quit`。

不适用：bridge 没有运行；本文档也不覆盖“直接在宿主机上使用 CLI”的场景。

## 前提

- bridge 已由宿主机侧启动，MCP 地址形如 `http://<bridge-host>:8787/mcp`。
- 项目路径必须是 **bridge 宿主机能访问的绝对路径**（Windows 如 `C:\work\app`，Linux/macOS 如 `/work/app`）；Docker 容器内路径宿主机看不到。
- 宿主机上的开发者工具需要已登录，并在「设置 → 安全设置」中开启服务端口和 CLI/HTTP 调用。

可选连通性检查：

```bash
curl http://<bridge-host>:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 工具形状

MCP 工具名是 `cli`，`arguments` 的主要字段是 `tool` + `args`：

```json
{"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app", "--auto-port", "9420"]}}
```

- `tool`（必填）：CLI 子命令，当前支持 `auto`、`open`、`close`、`login`、`preview`、`upload`、`quit`。
- `args`（可选）：原样传给该子命令的参数数组；bridge 拼成 `cli <tool> <args...>`。
- `timeoutSeconds`（可选）：非 `auto` 命令的超时秒数，1–600；省略时用 bridge 的 `-cli-timeout`。
- 如果不确定某个子命令在当前 CLI 版本支持哪些参数，先发 `{"name":"cli","arguments":{"tool":"<命令>","args":["--help"]}}`，把输出读回来。
- 非 `auto` 命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 作为工具错误返回。

## `auto`：打开/复用自动化端口

**用途**：让开发者工具打开项目并开启自动化 WebSocket 端口，供 `miniprogram-automator` 连接。它会等待端口真正可连接，是唯一带“就绪等待”的命令。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app"]}}
```

**参数**：

| 参数              | 必填 | 说明                                                     |
|-------------------|------|----------------------------------------------------------|
| `--project`       | 是   | 宿主机上的项目绝对路径                                   |
| `--auto-port`     | 否   | 自动化端口，省略时用 bridge 的 `-auto-port`（默认 9420） |
| `--auto-account`  | 否   | 指定自动化使用的账号；原样透传                           |

**返回**：

```json
{
  "open": true,
  "port": 9420,
  "wsEndpoint": "ws://<bridge-host>:9420",
  "project": "C:\\work\\app",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

**注意**：

- `wsEndpoint` 是给客户端 `automator.connect()` 用的地址。
- 幂等：同一项目、同一端口已经打开时直接返回 `alreadyOpen: true`，不会重复启动 CLI。
- 一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先 `close` A 或 `miniProgram.close()`，再打开 B。
- `alreadyOpen` 且 `project` 为空时，bridge 无法验证端口属于谁；连接后先做一次项目特有断言。

连接示例（在客户端执行）：

```js
const automator = require('miniprogram-automator')
const miniProgram = await automator.connect({ wsEndpoint })
```

连接断开、`/healthz` 的 `automationOpen` 为 `false`，或 automator 关闭了服务时，再调用一次 `auto`，然后重新 `connect`。

## `open`：打开项目窗口

**用途**：在宿主机上打开一个项目窗口。它只负责开窗，不打开自动化监听端口。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "open", "args": ["--project", "C:\\work\\app"]}}
```

**参数**：`--project`（必填，宿主机绝对路径）。

**返回**：`exitCode` / `stdout` / `stderr`。成功时通常 `exitCode: 0`。

**注意**：如果下一步要跑 automator，通常直接用 `auto`（它会开窗并开端口），不必先 `open` 再 `auto`。

## `close`：关闭项目窗口

**用途**：关闭宿主机上的项目窗口。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "close", "args": ["--project", "C:\\work\\app"]}}
```

**参数**：`--project`（必填，宿主机绝对路径）。

**返回**：`exitCode` / `stdout` / `stderr`。

**注意**：关闭窗口可能同时关闭它的自动化端口；需要继续测试时再调用 `auto`。如果只是想断开 automator 连接而不关窗口，用 `miniProgram.disconnect()` 或 `miniProgram.close()`，不要误用 `quit`。

## `login`：登录开发者工具

**用途**：触发宿主机上开发者工具的登录流程，通常是输出二维码，由用户在宿主机侧扫码。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "login"}}
```

**参数**：无必填参数；不同 CLI 版本可能支持 `--qr-format` / `--qr-output`，可先发 `{"name":"cli","arguments":{"tool":"login","args":["--help"]}}` 确认。

**返回**：`exitCode` / `stdout` / `stderr`。二维码可能在 `stdout`，也可能在宿主机弹窗。

**注意**：`login` 是少数需要用户交互的命令。调用后要提醒用户在宿主机上扫码；不要假设调用返回就代表已登录。后续命令若提示未登录，重新走 `login`。

## `preview`：生成预览二维码

**用途**：在宿主机上编译项目并生成预览二维码，供真机扫码预览。预览不等于上传体验版。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "preview", "args": ["--project", "C:\\work\\app"]}}
```

**常用参数**：

| 参数          | 必填 | 说明                                                              |
|---------------|------|-------------------------------------------------------------------|
| `--project`   | 是   | 宿主机项目绝对路径                                                |
| `--qr-format` | 否   | 二维码输出形式，如 `terminal`、`image`、`base64`；以当前 CLI 为准 |
| `--qr-output` | 否   | 二维码图片输出到宿主机上的某个路径                                |

**返回**：`exitCode` / `stdout` / `stderr`；二维码内容/路径按 `--qr-format` / `--qr-output` 决定。

**注意**：如果只需要“看一眼”而不需要自动化，可优先用 wechatide 的 `auto_preview`（见 `wechatide/SKILL.md`）；需要原生 CLI 预览时再用本命令。

## `upload`：上传体验版

**用途**：把宿主机上的项目上传为体验版（或按 CLI 支持的上传目标）。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "upload", "args": ["--project", "C:\\work\\app", "--version", "1.0.0", "--desc", "test build"]}}
```

**常用参数**：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `--project` | 是 | 宿主机项目绝对路径 |
| `--version` | 通常是 | 上传版本号，如 `1.0.0` |
| `--desc` | 通常是 | 版本描述/备注 |

**返回**：`exitCode` / `stdout` / `stderr`。上传结果和失败原因读输出。

**注意**：上传前通常需要登录；如果提示未登录，先 `login`。上传可能触发宿主机上的确认弹窗，必要时让用户在宿主机确认。

## `quit`：退出开发者工具

**用途**：退出宿主机上的微信开发者工具。

**调用**：

```json
{"name": "cli", "arguments": {"tool": "quit"}}
```

**参数**：无。

**返回**：`exitCode` / `stdout` / `stderr`。

**注意**：`quit` 会关闭开发者工具及其所有项目窗口和自动化端口；只应在确实要结束会话时使用。不要用 `quit` 代替 `close` 来切换单个项目。

## 结果与错误

| 情况 | 表现 | 处理 |
| --- | --- | --- |
| 命令成功 | `exitCode: 0` | 读 `stdout` |
| 命令失败 | 非零 `exitCode`，工具标记为错误 | 先读 `stderr` / `stdout`，不要盲目重试 |
| 输出过长 | `truncated: true` | 只看末尾关键信息；需要完整输出时缩小命令范围 |
| 超时 | 工具返回超时错误 | CLI 可能仍在宿主机运行；先确认端口/进程，再决定是否重试 |

## 规则

- 你在客户端，命令由 bridge 在宿主机执行；不要把宿主机路径换成本地容器路径。
- 一个开发者工具实例同一时间只自动化一个项目；单 bridge 不支持多项目并发。真要并行，需要多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。
- 端口已为 A 打开时请求 B 会报错；先关闭 A，再打开 B。
- 工具错误会附带截断后的 CLI 输出，先读它再重试；不要对同一错误盲目循环调用。

## 排障

| 现象 | 处理 |
| --- | --- |
| `connect ECONNREFUSED` / 连接超时 | 自动化端口没开或已关闭：调用 `cli` 的 `auto`；确认宿主机防火墙放行 `wsEndpoint` 的端口 |
| 连不上 8787 | bridge 是否监听 `0.0.0.0`；客户端到宿主机的网络/端口是否可达 |
| `project path ... not accessible` | 传宿主机路径，不要传客户端容器路径 |
| CLI 提示未登录 | 调用 `login`，让用户在宿主机扫码；或让用户在宿主机开发者工具里登录 |
| `already open for project ...` | 端口已被另一个项目占用：先关闭那个项目，或改用另一个 IDE 实例 |
| `simulator launch failed` | 同一 IDE 实例有多个项目在抢自动化资源：只保留一个项目，或改用多实例 |

本文档通过 `cli_skill` 工具和 `cli://skill/SKILL.md` resource 提供。
