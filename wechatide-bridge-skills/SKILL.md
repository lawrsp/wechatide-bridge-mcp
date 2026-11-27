---
name: wechatide-bridge
description: "Use when you are on a client machine (Docker/WSL container or another host on the LAN) and need to run WeChat DevTools commands on a host where the DevTools CLIs are installed. The wechatide-bridge MCP server forwards one call to one CLI on that host: `cli` (native WeChat DevTools CLI) or `wechatide` (wechatide CLI). Read this skill first; it routes to cli/SKILL.md and wechatide/SKILL.md."
---

# wechatide-bridge

> 你运行在客户端；bridge 运行在宿主机。下面的所有命令都是 MCP 调用。

## 这是什么

你在客户端（Docker/WSL 容器、局域网机器等），bridge 运行在安装了微信开发者工具 CLI 的宿主机上。你发一次 MCP 工具调用，bridge 把退出码和输出返回给你。

| 你要做的事                                             | MCP 工具    | bridge 在宿主机执行的命令     | 详细文档             |
|--------------------------------------------------------|-------------|-------------------------------|----------------------|
| 开发者工具原生 CLI：自动化端口、开窗、登录、预览、上传 | `cli`       | `cli` / `cli.bat`             | `cli/SKILL.md`       |
| wechatide CLI：项目、编译、调试、云开发                | `wechatide` | `wechatide` / `wechatide.cmd` | `wechatide/SKILL.md` |

路径参数必须是**宿主机上的绝对路径**，客户端容器内的路径宿主机看不到。

## 开始之前

- bridge 由宿主机侧部署并启动；本技能不负责安装或启动 bridge。你只需要拿到 MCP 地址。
- MCP 地址：`http://<bridge-host>:8787/mcp`（Streamable HTTP）。
- 可选连通性检查：`GET http://<bridge-host>:8787/healthz`，返回 `{"ok":true,"autoPort":9420,"automationOpen":false}`。

## 先去哪里

- 跑 `miniprogram-automator`、打开/重开自动化端口，或执行 `auto`、`open`、`close`、`login`、`preview`、`upload`、`quit` → 读 `cli/SKILL.md`。
- 项目窗口、编译、预览上传、调试取证、云开发 → 读 `wechatide/SKILL.md`。
- 只想确认 bridge 是否活着 → 上面的 `/healthz`。

## 调用方式

`cli` 的参数是“子命令 + 参数”：

```json
{"name": "cli", "arguments": {"tool": "auto", "args": ["--project", "C:\\work\\app", "--auto-port", "9420"]}}
```

`wechatide` 的参数是“工具名 + 参数”，另可带 `client`、`token`、`timeoutSeconds`：

```json
{"name": "wechatide", "arguments": {"client": "Cursor", "tool": "check_wechatide_status", "args": ["--skill-version", "0.3.11"]}}
```

调用结果：

- `cli` 的 `auto` 返回 `open`、`port`、`wsEndpoint`、`project`、`alreadyOpen`、`launched`、`elapsedMs`。
- `cli` 的其他命令返回 `exitCode`、`stdout`、`stderr`、`durationMs`、`truncated`；非零 `exitCode` 会标成工具错误。
- `wechatide` 的返回由具体工具决定；异步任务返回 `pending + taskId`，按 `wechatide/SKILL.md` 的异步规则处理。

## 本技能包含的文档

- `cli/SKILL.md`：cli 每个支持命令、参数、返回和注意事项。
- `wechatide/SKILL.md`：wechatide 参考文档入口；同目录下还有上游的 scene、references 和 scripts，共 24 个文件。

通过 MCP 也可以读取这三组原文（它们是资源工具，**不产生额外技能入口**）：

- `cli_skill` / `cli://skill/<path>`
- `wechatide_skill` / `wechatide://skill/<path>`
- `wechatide_bridge_skill` / `wechatide-bridge://skill/<path>`

## 边界

- bridge 本身没有鉴权；能访问 bridge 所在主机的 8787 的客户端可以在宿主机执行这两个 CLI 的已支持命令。
- bridge 只负责转发 CLI 调用，不替调用方决定项目、端口或登录状态。
- `wechatide` 参考里的 installer `node` 脚本、`project-config` 本地文件编辑不是 CLI 调用，不在 bridge 处理范围；这些步骤需要宿主机侧完成，或由用户处理。
- 自动化端口与 bridge 端口是两个端口：8787 用于 MCP，9420（或 `--auto-port`）用于 automator 的 WebSocket。



