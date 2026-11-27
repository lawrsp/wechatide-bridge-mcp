---
description: "Use when driving the native WeChat DevTools CLI (cli.bat on Windows, cli elsewhere) through the wechatide-bridge MCP server: opening/reopening the automation port for miniprogram-automator, and running selected DevTools CLI commands (auto, open, close, login, preview, upload, quit) on the bridge host."
---

# 微信开发者工具 CLI（通过 wechatide-bridge）

> `wechatide-bridge` 是运行在宿主机上的 MCP 转发程序；本文档只描述它的 `cli` 工具。`wechatide` 是另一个 CLI，见 `../wechatide/SKILL.md`。

## 何时使用

- 本机跑 `miniprogram-automator`，而微信开发者工具运行在 bridge 所在宿主机。
- 需要打开、复用或重新打开开发者工具的自动化端口。
- 需要在宿主机上执行 `cli.bat` 的 `open`、`close`、`login`、`preview`、`upload`、`quit` 等命令。

不适用：bridge 没有运行；或者你就在宿主机上，可以直接调用 `cli`。

## 前提

- bridge 已在能执行开发者工具 CLI 的宿主机上运行，MCP 地址形如 `http://<bridge-host>:8787/mcp`。
- 项目路径必须是 **bridge 宿主机能访问的绝对路径**（Windows 如 `C:\work\app`，Linux/macOS 如 `/work/app`）；Docker 容器内路径不可用。

连通性检查：

```bash
curl http://<bridge-host>:8787/healthz
# {"autoPort":9420,"automationOpen":false,"ok":true}
```

## 工具

MCP 工具名是 `cli`，`arguments` 结构固定为：

```json
{"tool": "auto", "args": ["--project", "C:\\work\\app", "--auto-port", "9420"]}
```

- `tool`（必填）：CLI 子命令。当前支持 `auto`、`open`、`close`、`login`、`preview`、`upload`、`quit`。
- `args`（可选）：原样传给该子命令的参数数组，命令结构就是 `cli <tool> <args...>`。
- 非 `auto` 命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 作为工具错误返回。

### `tool: auto`

`auto` 是唯一带就绪等待的命令：调用 `cli auto --project <路径> --auto-port <端口>`，等待端口可连接后返回自动化状态。

```json
{"tool": "auto", "args": ["--project", "C:\\work\\app"]}
```

`--auto-port` 可省略，省略时用 bridge 的 `-auto-port`（默认 9420）；其他 `auto` 参数（如 `--auto-account`、`--trust-project`）会继续透传给 CLI。

返回：

```json
{
  "open": true,
  "port": 9420,
  "wsEndpoint": "ws://<bridge-host>:9420",
  "project": "C:/work/app",
  "alreadyOpen": false,
  "launched": true,
  "elapsedMs": 4200
}
```

**幂等**：端口已经为同一项目打开时直接返回 `alreadyOpen: true`，不会重复启动 CLI。

用返回的 `wsEndpoint` 连接：

```js
const automator = require('miniprogram-automator')
const miniProgram = await automator.connect({ wsEndpoint })
```

如果连接断开、`/healthz` 显示 `automationOpen:false`，或 automator 关闭了服务，再次调用 `auto` 后重新 `connect`。

### 其他命令

参数原样透传，返回 CLI 的退出码和输出。示例：

```json
{"tool": "close", "args": ["--project", "C:\\work\\app"]}
```

```json
{"tool": "open", "args": ["--project", "C:\\work\\app"]}
```

```json
{"tool": "login"}
```

```json
{"tool": "preview", "args": ["--project", "C:\\work\\app"]}
```

```json
{"tool": "upload", "args": ["--project", "C:\\work\\app", "--version", "1.0.0", "--desc", "test"]}
```

```json
{"tool": "quit"}
```

`close` 会关闭项目窗口，可能同时关闭它的自动化端口；需要重开时再调用 `auto`。

## 规则

- 一个开发者工具实例同一时间只自动化一个项目。端口已为 A 打开时请求 B 会报错；先关闭 A（`close`、`miniProgram.close()` 或关闭开发者工具窗口），再打开 B。
- `alreadyOpen` 且 `project` 为空时，bridge 无法验证端口属于谁；连接后先做一次项目特有断言。
- 单个 bridge 不支持多项目并发。真要并行，需要多个开发者工具实例（独立安装副本、独立 user-data 目录、各自端口）和多个 bridge 实例。
- 工具错误会附带截断后的 CLI 输出，先读它再重试；不要对同一错误盲目循环调用。

本文档通过 `cli_skill` 工具和 `cli://skill/SKILL.md` resource 提供

## 排障

| 现象                              | 处理                                                                          |
|-----------------------------------|-------------------------------------------------------------------------------|
| `connect ECONNREFUSED` / 连接超时 | 端口没开或已关闭：调用 `cli` 的 `auto`；确认宿主机防火墙放行对应端口          |
| 连不上 8787                       | bridge 是否监听 `0.0.0.0`；客户端到宿主机的网络/端口是否可达                  |
| `project path ... not accessible` | 传宿主机路径，不要传客户端容器路径                                            |
| CLI 失败 / 提示登录               | 在宿主机开发者工具里登录，并在「设置 → 安全设置」开启服务端口和 CLI/HTTP 调用 |
| `already open for project ...`    | 端口已被另一个项目占用：先关闭那个项目，或改用另一个 IDE 实例                 |
| `simulator launch failed`         | 同一 IDE 实例有多个项目在抢自动化资源：只保留一个项目，或改用多实例           |
